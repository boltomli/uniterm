package session

import (
	"strings"
	"testing"
)

// Regression (2026-12-12 audit F-b718622fa8): a one-shot helper must not buffer
// unbounded remote output.
func TestCappedBufferStopsAtLimit(t *testing.T) {
	c := newCappedBuffer(8)
	if _, err := c.Write([]byte("abc")); err != nil {
		t.Fatalf("write under the cap: %v", err)
	}
	// A write that crosses the cap stores the prefix and fails.
	n, err := c.Write([]byte("defghij"))
	if err != errCappedBufferExceeded {
		t.Fatalf("crossing write error = %v, want errCappedBufferExceeded", err)
	}
	if n != 5 {
		t.Fatalf("crossing write stored %d bytes, want 5", n)
	}
	if got := c.String(); got != "abcdefgh" {
		t.Fatalf("buffer = %q, want %q", got, "abcdefgh")
	}
	// Once full, every further write fails without growing.
	if _, err := c.Write([]byte("x")); err != errCappedBufferExceeded {
		t.Fatalf("write on a full buffer error = %v, want errCappedBufferExceeded", err)
	}
	if c.Len() != 8 {
		t.Fatalf("buffer grew to %d bytes", c.Len())
	}
}

// Regression (2026-12-12 audit F-f108edcf34): the tracked terminal line is
// bounded, so remote output without a newline cannot grow it forever.
func TestScreenLineTrackerCapsLine(t *testing.T) {
	var tr screenLineTracker
	huge := strings.Repeat("A", maxScreenLineRunes*4)
	tr.Feed(huge)
	if len(tr.line) > maxScreenLineRunes {
		t.Fatalf("tracked line grew to %d runes, want <= %d", len(tr.line), maxScreenLineRunes)
	}
	// A remote-chosen cursor column does not make the next write allocate it.
	var tr2 screenLineTracker
	tr2.Feed("\x1b[999999999G")
	tr2.Feed("x")
	if len(tr2.line) > maxScreenLineRunes {
		t.Fatalf("cursor column made the line %d runes", len(tr2.line))
	}
}
