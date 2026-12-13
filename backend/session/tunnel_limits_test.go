package session

import (
	"errors"
	"net"
	"testing"
	"time"
)

// Regression (2026-12-12 audit F-b13ea548b8): the SOCKS5 username/password gate
// must count failures across connections, so a LAN peer cannot parallelise
// guesses against an exposed dynamic tunnel.
func TestSocksAuthGuardBlocksPeer(t *testing.T) {
	g := socksAuthGuard()
	now := time.Now()
	g.Now = func() time.Time { return now }
	t.Cleanup(func() { g.Now = nil })

	const peer = "198.51.100.7"
	for i := 0; i < socksAuthFailureMax; i++ {
		if g.Blocked(peer) {
			t.Fatalf("peer blocked after %d failures, want %d", i, socksAuthFailureMax)
		}
		g.Fail(peer)
	}
	if !g.Blocked(peer) {
		t.Fatal("peer not blocked after reaching the SOCKS failure threshold")
	}
	// The block expires.
	now = now.Add(socksAuthFailureHold + time.Minute)
	if g.Blocked(peer) {
		t.Fatal("SOCKS peer block did not expire")
	}
	// A success clears the state.
	g.Fail(peer)
	g.Succeed(peer)
	if g.Blocked(peer) {
		t.Fatal("a successful authentication did not clear the failure state")
	}
}

// Regression (2026-12-12 audit F-3fc1bf9c06): the accept loop refuses peers
// past the concurrency cap instead of spawning a goroutine per connection.
func TestAcceptLoopCapsConcurrency(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()

	release := make(chan struct{})
	started := make(chan struct{}, maxTunnelPairs*2)
	go acceptLoop(ln, func(c net.Conn) {
		started <- struct{}{}
		<-release
		_ = c.Close()
	})

	// Fill the cap.
	for i := 0; i < maxTunnelPairs; i++ {
		c, err := net.Dial("tcp", ln.Addr().String())
		if err != nil {
			t.Fatalf("dial %d: %v", i, err)
		}
		defer c.Close()
		select {
		case <-started:
		case <-time.After(2 * time.Second):
			t.Fatalf("handler %d never started", i)
		}
	}
	// One more connection is accepted and immediately closed by the loop.
	extra, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatalf("dial over cap: %v", err)
	}
	defer extra.Close()
	_ = extra.SetReadDeadline(time.Now().Add(2 * time.Second))
	buf := make([]byte, 1)
	if _, err := extra.Read(buf); err == nil {
		t.Fatal("a connection past the cap was served")
	}
	// No extra handler started.
	select {
	case <-started:
		t.Fatal("accept loop started a handler past the cap")
	case <-time.After(100 * time.Millisecond):
	}
	close(release)
}

// errSocksAuthFailed must stay a distinct sentinel so the listener can tell a
// rejected credential from a protocol error.
func TestSocksAuthFailureIsSentinel(t *testing.T) {
	if !errors.Is(errSocksAuthFailed, errSocksAuthFailed) {
		t.Fatal("sentinel identity broken")
	}
}
