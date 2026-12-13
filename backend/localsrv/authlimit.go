package localsrv

import (
	"bufio"
	"errors"
	"net"
	"sync"
	"time"
)

// peerAuthGuard bounds failed authentication attempts per peer address *across
// TCP connections*.
//
// The per-connection counters (ftpMaxLoginAttempts, telnetMaxPasswordAttempts)
// only slow a single connection down: the counters live inside the accepted
// connection's handler, so a peer that reconnects resets them and can guess the
// shared credential at connection-per-guess speed (X-90e38d8084,
// X-eeddbcf25c). The durable bound therefore lives here, keyed on the peer
// address, and survives the connection that carried the failures.
type peerAuthGuard struct {
	mu       sync.Mutex
	peers    map[string]*peerAuthState
	max      int
	window   time.Duration
	cooldown time.Duration
	now      func() time.Time
}

type peerAuthState struct {
	failures int
	first    time.Time
	blocked  time.Time // non-zero while the peer is in cooldown
}

const (
	// peerAuthMaxFailures is how many failed attempts a single address may make
	// inside peerAuthWindow before it is refused outright.
	peerAuthMaxFailures = 8
	peerAuthWindow      = 10 * time.Minute
	peerAuthCooldown    = 15 * time.Minute
	// peerAuthMaxEntries caps the guard's own memory: a peer address only
	// occupies a slot while it has live failures/blocks.
	peerAuthMaxEntries = 4096
)

func newPeerAuthGuard(max int, window, cooldown time.Duration) *peerAuthGuard {
	return &peerAuthGuard{
		peers:    make(map[string]*peerAuthState),
		max:      max,
		window:   window,
		cooldown: cooldown,
		now:      time.Now,
	}
}

// peerHost returns the host part of a net.Addr (the "address" the guard keys
// on — ports change on every reconnect, so they must not be part of the key).
func peerHost(addr net.Addr) string {
	if addr == nil {
		return ""
	}
	if host, _, err := net.SplitHostPort(addr.String()); err == nil {
		return host
	}
	return addr.String()
}

// blocked reports whether the peer is currently in cooldown. Expired entries
// are dropped, so the map stays bounded by the number of peers with live state.
func (g *peerAuthGuard) blocked(peer string) bool {
	if g == nil || peer == "" {
		return false
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	st, ok := g.peers[peer]
	if !ok {
		return false
	}
	now := g.now()
	if !st.blocked.IsZero() {
		if now.Before(st.blocked) {
			return true
		}
		delete(g.peers, peer)
		return false
	}
	if now.Sub(st.first) > g.window {
		delete(g.peers, peer)
	}
	return false
}

// fail records one failed attempt and starts the cooldown once the peer crosses
// the threshold.
func (g *peerAuthGuard) fail(peer string) {
	if g == nil || peer == "" {
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	now := g.now()
	st, ok := g.peers[peer]
	if !ok {
		if len(g.peers) >= peerAuthMaxEntries {
			g.pruneLocked(now)
			if len(g.peers) >= peerAuthMaxEntries {
				// Still full: drop an arbitrary entry rather than grow without
				// bound. A blocked peer keeps its slot (see pruneLocked).
				for k := range g.peers {
					delete(g.peers, k)
					break
				}
			}
		}
		st = &peerAuthState{first: now}
		g.peers[peer] = st
	}
	if now.Sub(st.first) > g.window {
		st.failures = 0
		st.first = now
	}
	st.failures++
	if st.failures >= g.max {
		st.blocked = now.Add(g.cooldown)
	}
}

// succeed clears the peer's failure state after a successful authentication.
func (g *peerAuthGuard) succeed(peer string) {
	if g == nil || peer == "" {
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	delete(g.peers, peer)
}

// pruneLocked drops entries whose window expired. Caller holds g.mu.
func (g *peerAuthGuard) pruneLocked(now time.Time) {
	for k, st := range g.peers {
		if !st.blocked.IsZero() {
			if !now.Before(st.blocked) {
				delete(g.peers, k)
			}
			continue
		}
		if now.Sub(st.first) > g.window {
			delete(g.peers, k)
		}
	}
}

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
