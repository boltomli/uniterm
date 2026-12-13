package session

import (
	"bufio"
	"strings"
	"testing"
)

// Regression (2026-12-12 audit F-54c69dcdb6): the exec-fallback marker scan must
// stop at the marker (normal case) and refuse to scan login noise without
// bound.
func TestSkipToMarkerBounded(t *testing.T) {
	r := bufio.NewReader(strings.NewReader("MOTD\nlast login\n__SFTP_MARKER__\nrest"))
	if err := skipToMarker(r, "__SFTP_MARKER__"); err != nil {
		t.Fatalf("normal scan: %v", err)
	}
	rest, _ := r.ReadString('\n')
	if rest != "rest" {
		t.Fatalf("reader position after the marker = %q", rest)
	}

	// Noise without the marker: a small amount is a plain "marker missing".
	r = bufio.NewReader(strings.NewReader("MOTD\n"))
	if err := skipToMarker(r, "__SFTP_MARKER__"); err == nil {
		t.Fatal("missing marker was accepted")
	}

	// A server that streams noise forever must be refused at the bound rather
	// than read until EOF (which never comes on a live session).
	huge := strings.Repeat("noise line without a marker\n", 10000)
	r = bufio.NewReader(strings.NewReader(huge))
	if err := skipToMarker(r, "__SFTP_MARKER__"); err == nil {
		t.Fatal("unbounded noise was scanned without hitting the bound")
	}
}
