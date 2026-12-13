package utils

import (
	"bytes"
	"errors"
)

// ErrCappedBufferExceeded reports that a stream wrote more than the caller's
// bound. Returning it from Write stops the copy that feeds the buffer.
var ErrCappedBufferExceeded = errors.New("output exceeded the buffer limit")

// CappedBuffer collects up to Max bytes and fails the write beyond that, so a
// remote endpoint (SSH server, cluster API) cannot make the backend buffer
// unbounded output. Used for one-shot command capture and pod-exec streams.
type CappedBuffer struct {
	max int64
	buf bytes.Buffer
}

func NewCappedBuffer(max int64) *CappedBuffer {
	return &CappedBuffer{max: max}
}

func (c *CappedBuffer) Write(p []byte) (int, error) {
	remaining := c.max - int64(c.buf.Len())
	if remaining <= 0 {
		return 0, ErrCappedBufferExceeded
	}
	if int64(len(p)) > remaining {
		n, _ := c.buf.Write(p[:remaining])
		return n, ErrCappedBufferExceeded
	}
	return c.buf.Write(p)
}

func (c *CappedBuffer) String() string { return c.buf.String() }

func (c *CappedBuffer) Bytes() []byte { return c.buf.Bytes() }

func (c *CappedBuffer) Len() int { return c.buf.Len() }
