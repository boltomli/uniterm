package session

import (
	"bytes"
	"errors"
)

// errCappedBufferExceeded reports that a remote stream wrote more than the
// caller's bound. Returning it from Write stops the copy that feeds the buffer.
var errCappedBufferExceeded = errors.New("remote output exceeded the buffer limit")

// cappedBuffer collects up to max bytes of remote output and fails the write
// beyond that, so a one-shot command cannot make the backend buffer unbounded
// output (F-b718622fa8: sshRunCommand's stdout/stderr).
type cappedBuffer struct {
	max int64
	buf bytes.Buffer
}

func newCappedBuffer(max int64) *cappedBuffer {
	return &cappedBuffer{max: max}
}

func (c *cappedBuffer) Write(p []byte) (int, error) {
	remaining := c.max - int64(c.buf.Len())
	if remaining <= 0 {
		return 0, errCappedBufferExceeded
	}
	if int64(len(p)) > remaining {
		n, _ := c.buf.Write(p[:remaining])
		return n, errCappedBufferExceeded
	}
	return c.buf.Write(p)
}

func (c *cappedBuffer) String() string { return c.buf.String() }

func (c *cappedBuffer) Len() int { return c.buf.Len() }

const (
	// maxSSHRunStdoutBytes bounds one sshRunCommand stdout capture (shell
	// integration probes: prompt markers, tmux/integration snippets).
	maxSSHRunStdoutBytes = 4 << 20
	// maxSSHRunStderrBytes is the stderr bound; it is only used for the error
	// message tail.
	maxSSHRunStderrBytes = 256 << 10
)
