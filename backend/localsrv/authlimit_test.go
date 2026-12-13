package localsrv

import (
	"bufio"
	"strings"
	"testing"
	"time"
)

// Regression (2026-12-12 audit X-90e38d8084 / X-eeddbcf25c): the per-connection
// attempt counters reset on every reconnect, so the durable bound must be keyed
// on the peer address and outlive the connection.
func TestPeerAuthGuardBlocksAcrossConnections(t *testing.T) {
	g := newPeerAuthGuard(3, time.Minute, 10*time.Minute)
	now := time.Now()
	g.Now = func() time.Time { return now }

	const peer = "192.0.2.10"
	for i := 0; i < 3; i++ {
		if g.Blocked(peer) {
			t.Fatalf("peer blocked after %d failures, want 3", i)
		}
		g.Fail(peer)
	}
	if !g.Blocked(peer) {
		t.Fatal("peer not blocked after reaching the failure threshold")
	}
	// Another peer is unaffected.
	if g.Blocked("192.0.2.11") {
		t.Fatal("a different peer inherited the block")
	}
	// A successful login clears the state of that peer.
	g.Succeed("192.0.2.11")
	g.Succeed(peer)
	if g.Blocked(peer) {
		t.Fatal("successful authentication did not clear the block")
	}

	// The block expires after the cooldown.
	now = now.Add(11 * time.Minute)
	if g.Blocked(peer) {
		t.Fatal("block did not expire after the cooldown")
	}
}

// TestPeerAuthGuardWindowSlides: failures older than the window do not count.
func TestPeerAuthGuardWindowSlides(t *testing.T) {
	g := newPeerAuthGuard(2, time.Minute, time.Minute)
	now := time.Now()
	g.Now = func() time.Time { return now }
	const peer = "192.0.2.20"
	g.Fail(peer)
	now = now.Add(2 * time.Minute) // window passed
	g.Fail(peer)
	if g.Blocked(peer) {
		t.Fatal("a stale failure counted toward the threshold")
	}
}

// Regression (2026-12-12 audit F-403899c087): a control line without a newline
// must be refused at the bound instead of being accumulated forever.
func TestReadLineBounded(t *testing.T) {
	const limit = 64

	line, err := readLineBounded(bufio.NewReader(strings.NewReader("USER anonymous\r\n")), limit)
	if err != nil || line != "USER anonymous\r\n" {
		t.Fatalf("readLineBounded(normal) = %q, %v", line, err)
	}

	long := strings.Repeat("A", limit*4)
	if _, err := readLineBounded(bufio.NewReader(strings.NewReader(long)), limit); err != errLineTooLong {
		t.Fatalf("readLineBounded(long) error = %v, want errLineTooLong", err)
	}

	// A long line split across the bufio buffer still trips the bound.
	if _, err := readLineBounded(bufio.NewReaderSize(strings.NewReader(long+"\n"), 16), limit); err != errLineTooLong {
		t.Fatalf("readLineBounded(buffered long) error = %v, want errLineTooLong", err)
	}
}
