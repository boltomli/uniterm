// Copyright (c) 2025-present 南大通用数据技术股份有限公司 (GBase)
// All Rights Reserved.
// See LICENSE for full terms.

package transport

import (
	"bytes"
	"fmt"
	"net"
	"time"

	"gitee.com/GBase8s/go-gbase8s/internal/constants"
)

// + debug conn not log
type wireTraceConn struct {
	net.Conn
	// redact 列出需要在转储前抹掉的字节序列（如登录包里的密码），为空时行为与以前完全一致。
	redact [][]byte
}

func (wtc *wireTraceConn) Write(b []byte) (n int, err error) {
	n, err = wtc.Conn.Write(b)
	if n > 0 {
		now := time.Now().Format(time.StampMilli)
		fmt.Printf("[TRACE][SEND][%s][%s] → \n", now, sqlCommandNameFromBytes(b))
		printHexDump(maskSecret(b[:n], wtc.redact))
	}
	return
}

func (wtc *wireTraceConn) Read(b []byte) (n int, err error) {
	n, err = wtc.Conn.Read(b)
	if n > 0 {
		now := time.Now().Format(time.StampMilli)
		received := maskSecret(b[:n], wtc.redact)
		fmt.Printf("[TRACE][RECV][%s][%s] ← \n", now, sqlCommandNameFromBytes(b))
		printHexDump(received)
	}
	return
}

func maskSecret(data []byte, redact [][]byte) []byte {
	if len(redact) == 0 {
		return data
	}
	out := make([]byte, len(data))
	copy(out, data)
	for _, secret := range redact {
		if len(secret) == 0 {
			continue
		}
		for i := 0; i+len(secret) <= len(out); {
			if bytes.Equal(out[i:i+len(secret)], secret) {
				for j := i; j < i+len(secret); j++ {
					out[j] = '*'
				}
				i += len(secret)
			} else {
				i++
			}
		}
	}
	return out
}

func printHexDump(data []byte) {
	if len(data) == 0 {
		fmt.Println("(empty)")
		return
	}
	const bytesPerLine = 16
	for i := 0; i < len(data); i += bytesPerLine {
		offset := i
		end := i + bytesPerLine
		if end > len(data) {
			end = len(data)
		}
		line := data[i:end]
		fmt.Printf("    %04x   ", offset)
		for j := 0; j < bytesPerLine; j++ {
			if j < len(line) {
				fmt.Printf("%02x ", line[j])
			} else {
				fmt.Print("   ")
			}
			if j == 7 {
				fmt.Print(" ")
			}
		}
		fmt.Print("  ")
		for j := 0; j < len(line); j++ {
			c := line[j]
			if c >= 32 && c <= 126 {
				fmt.Printf("%c", c)
			} else {
				fmt.Print(".")
			}
		}
		fmt.Println()
	}
}

func sqlCommandNameFromBytes(data []byte) string {
	if data == nil {
		return "INCOMPLETE SQTYPE"
	}
	if len(data) < 2 {
		return "INVALID DATA"
	}
	t := uint16(data[0])<<8 | uint16(data[1])
	return constants.SQLCommandType(t).String()
}
