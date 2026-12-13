package utils

import (
	"net"
	"sync"
	"time"
)

// PeerAuthGuard bounds failed authentication attempts per peer address across
// connections.
//
// Per-connection counters only slow a single connection down: a peer that
// reconnects resets them, so the durable bound lives here, keyed on the peer
// address, and survives the connection that carried the failures. Used by the
// local FTP/Telnet services (X-90e38d8084, X-eeddbcf25c) and by the dynamic
// SOCKS5 tunnel listener (F-b13ea548b8).
type PeerAuthGuard struct {
	// Now is the clock; tests replace it. Nil means time.Now.
	Now func() time.Time

	mu       sync.Mutex
	peers    map[string]*peerAuthState
	max      int
	window   time.Duration
	cooldown time.Duration
}

type peerAuthState struct {
	failures int
	first    time.Time
	blocked  time.Time // non-zero while the peer is in cooldown
}

// maxPeerAuthEntries caps the guard's own memory: an address only occupies a
// slot while it has live failures or a live block.
const maxPeerAuthEntries = 4096

// NewPeerAuthGuard returns a guard that blocks an address after max failures
// inside window, for cooldown.
func NewPeerAuthGuard(max int, window, cooldown time.Duration) *PeerAuthGuard {
	return &PeerAuthGuard{
		peers:    make(map[string]*peerAuthState),
		max:      max,
		window:   window,
		cooldown: cooldown,
	}
}

func (g *PeerAuthGuard) clock() time.Time {
	if g != nil && g.Now != nil {
		return g.Now()
	}
	return time.Now()
}

// PeerHost returns the host part of a net.Addr: the key the guard uses, since
// ports change on every reconnect.
func PeerHost(addr net.Addr) string {
	if addr == nil {
		return ""
	}
	if host, _, err := net.SplitHostPort(addr.String()); err == nil {
		return host
	}
	return addr.String()
}

// Blocked reports whether the peer is currently in cooldown. Expired entries
// are dropped, so the map stays bounded by the number of peers with live state.
func (g *PeerAuthGuard) Blocked(peer string) bool {
	if g == nil || peer == "" {
		return false
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	st, ok := g.peers[peer]
	if !ok {
		return false
	}
	now := g.clock()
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

// Fail records one failed attempt and starts the cooldown once the peer
// crosses the threshold.
func (g *PeerAuthGuard) Fail(peer string) {
	if g == nil || peer == "" {
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	now := g.clock()
	st, ok := g.peers[peer]
	if !ok {
		if len(g.peers) >= maxPeerAuthEntries {
			g.pruneLocked(now)
			if len(g.peers) >= maxPeerAuthEntries {
				// Still full: drop an arbitrary entry rather than grow without
				// bound.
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

// Succeed clears the peer's failure state after a successful authentication.
func (g *PeerAuthGuard) Succeed(peer string) {
	if g == nil || peer == "" {
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	delete(g.peers, peer)
}

// pruneLocked drops entries whose window expired. Caller holds g.mu.
func (g *PeerAuthGuard) pruneLocked(now time.Time) {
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
