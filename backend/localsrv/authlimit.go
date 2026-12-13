package localsrv

import (
	"bufio"
	"errors"
	"net"
	"time"

	"github.com/ys-ll/uniterm/backend/utils"
)

// FTP and Telnet share the peer-scoped failure guard: the per-connection
// counters only slow one connection down, so the durable bound lives in
// utils.PeerAuthGuard, keyed on the peer address (X-90e38d8084,
// X-eeddbcf25c).
type peerAuthGuard = utils.PeerAuthGuard

const (
	// peerAuthMaxFailures is how many failed attempts a single address may make
	// inside peerAuthWindow before it is refused outright.
	peerAuthMaxFailures = 8
	peerAuthWindow      = 10 * time.Minute
	peerAuthCooldown    = 15 * time.Minute
)

func newPeerAuthGuard(max int, window, cooldown time.Duration) *peerAuthGuard {
	return utils.NewPeerAuthGuard(max, window, cooldown)
}

// peerHost returns the host part of a net.Addr (the guard's key).
func peerHost(addr net.Addr) string { return utils.PeerHost(addr) }

// errLineTooLong is returned when a peer sends a control line longer than the
// caller's bound, before the bytes are accumulated.
var errLineTooLong = errors.New("line too long")

// readLineBounded reads one newline-terminated line from r, refusing to
// accumulate more than max bytes. bufio's ReadString would keep growing the
// string until a newline arrived, so a peer that never sends one grows the
// backend's memory without bound (F-403899c087).
func readLineBounded(r *bufio.Reader, max int) (string, error) {
	var buf []byte
	for {
		chunk, err := r.ReadSlice('\n')
		if len(buf)+len(chunk) > max {
			return "", errLineTooLong
		}
		buf = append(buf, chunk...)
		switch err {
		case nil:
			return string(buf), nil
		case bufio.ErrBufferFull:
			continue
		default:
			return string(buf), err
		}
	}
}
