package session

import "github.com/ys-ll/uniterm/backend/utils"

// cappedBuffer is the shared bounded writer (utils.CappedBuffer): a one-shot
// remote capture must never grow without bound (F-b718622fa8).
type cappedBuffer = utils.CappedBuffer

func newCappedBuffer(max int64) *cappedBuffer { return utils.NewCappedBuffer(max) }

// errCappedBufferExceeded is returned by a write that crosses the bound.
var errCappedBufferExceeded = utils.ErrCappedBufferExceeded

const (
	// maxSSHRunStdoutBytes bounds one sshRunCommand stdout capture (shell
	// integration probes: prompt markers, tmux/integration snippets).
	maxSSHRunStdoutBytes = 4 << 20
	// maxSSHRunStderrBytes is the stderr bound; it is only used for the error
	// message tail.
	maxSSHRunStderrBytes = 256 << 10
)
