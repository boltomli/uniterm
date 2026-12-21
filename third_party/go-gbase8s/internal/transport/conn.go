// Copyright (c) 2025-present 南大通用数据技术股份有限公司 (GBase)
// All Rights Reserved.
// See LICENSE for full terms.

package transport

import (
	"bufio"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"sync"
	"time"
)

type conn struct {
	ioMu         sync.Mutex // 保护 reader/unread，读写共用
	stateMu      sync.Mutex // 只保护 netConn 指针与 closed 标志
	netConn      net.Conn
	reader       *bufio.Reader
	unread       []byte
	readTimeout  time.Duration
	writeTimeout time.Duration
	loc          *time.Location
	protoOut     bool
	closed       bool
}

type Options struct {
	KeepAlive    time.Duration
	TLSConfig    *tls.Config
	WireTrace    bool
	WireRedact   [][]byte
	ReadTimeout  time.Duration
	WriteTimeout time.Duration
	Location     *time.Location
}

var ErrConnClosed = errors.New("transport: connection is closed")

func Dial(ctx context.Context, network, addr string, opts Options) (Transport, error) {
	netConn, err := (&net.Dialer{KeepAlive: opts.KeepAlive}).DialContext(ctx, network, addr)
	if err != nil {
		return nil, err
	}

	if opts.TLSConfig != nil {
		// Clone：同一份配置会被连接池里的多条连接共用，每条连接用自己的副本
		tlsConn := tls.Client(netConn, opts.TLSConfig.Clone())
		if err := tlsConn.HandshakeContext(ctx); err != nil {
			_ = netConn.Close()
			var rhErr tls.RecordHeaderError
			if errors.As(err, &rhErr) {
				return nil, fmt.Errorf("tls handshake with %s: %w (the server is not speaking TLS on this port; "+
					"check that the port belongs to an onsocssl listener)", addr, err)
			}
			return nil, fmt.Errorf("tls handshake with %s: %w", addr, err)
		}
		netConn = tlsConn
	}

	if opts.WireTrace {
		netConn = &wireTraceConn{Conn: netConn, redact: opts.WireRedact}
	}

	return &conn{
		netConn:      netConn,
		reader:       bufio.NewReader(netConn),
		readTimeout:  opts.ReadTimeout,
		writeTimeout: opts.WriteTimeout,
		loc:          opts.Location,
	}, nil
}

// getConn 返回当前 netConn，若已关闭则返回 ErrConnClosed。
func (c *conn) getConn() (net.Conn, error) {
	c.stateMu.Lock()
	defer c.stateMu.Unlock()
	if c.closed {
		return nil, ErrConnClosed
	}
	return c.netConn, nil
}

func (c *conn) WriteMessage(msg []byte) error {
	nc, err := c.getConn()
	if err != nil {
		return err
	}

	c.ioMu.Lock()
	defer c.ioMu.Unlock()

	if c.writeTimeout != 0 {
		if err := nc.SetWriteDeadline(time.Now().Add(c.writeTimeout)); err != nil {
			return fmt.Errorf("failed to set write deadline: %w", err)
		}
	}

	if _, err := nc.Write(msg); err != nil {
		return fmt.Errorf("failed to write message: %w", err)
	}

	return nil
}

func (c *conn) ReadN(n int) ([]byte, error) {
	if n <= 0 {
		return []byte{}, nil
	}

	nc, err := c.getConn()
	if err != nil {
		return nil, err
	}

	c.ioMu.Lock()
	defer c.ioMu.Unlock()

	if c.readTimeout != 0 {
		if err := nc.SetReadDeadline(time.Now().Add(c.readTimeout)); err != nil {
			return nil, fmt.Errorf("failed to set read deadline(ReadN): %w", err)
		}
	}

	out := make([]byte, n)
	pos := 0

	if len(c.unread) > 0 {
		pos = copy(out, c.unread)
		if pos == len(c.unread) {
			c.unread = nil
		} else {
			c.unread = c.unread[pos:]
		}
	}

	if pos < n {
		if _, err := io.ReadFull(c.reader, out[pos:]); err != nil {
			return nil, fmt.Errorf("failed to read %d bytes: %w", n-pos, err)
		}
	}

	return out, nil
}

// Close 不持有 ioMu，因此即便有 ReadN/WriteMessage 正阻塞在网络 I/O 上，
// Close 依然能立刻关闭底层 socket，从而让阻塞的调用尽快返回错误。
func (c *conn) Close() error {
	c.stateMu.Lock()
	if c.closed {
		c.stateMu.Unlock()
		return nil
	}
	c.closed = true
	nc := c.netConn
	c.netConn = nil
	c.stateMu.Unlock()

	if nc == nil {
		return nil
	}
	return nc.Close()
}

func (c *conn) Unread(b []byte) error {
	if len(b) == 0 {
		return nil
	}

	c.ioMu.Lock()
	defer c.ioMu.Unlock()

	newUnread := make([]byte, len(b)+len(c.unread))
	copy(newUnread, b)
	copy(newUnread[len(b):], c.unread)

	c.unread = newUnread
	return nil
}

func (c *conn) Location() *time.Location {
	if c == nil || c.loc == nil {
		return time.UTC
	}
	return c.loc
}

func (c *conn) IsClosed() bool {
	c.stateMu.Lock()
	defer c.stateMu.Unlock()
	return c.closed
}

// SetProtoOut 记录本连接握手时协商出的输出标志。同一条连接同一时刻只被
// 一个 goroutine 使用（database/sql 保证），且写入发生在查询之前的握手阶段，
// 因此与 loc 一样无需加锁。
func (c *conn) SetProtoOut(v bool) { c.protoOut = v }

func (c *conn) ProtoOut() bool { return c != nil && c.protoOut }
