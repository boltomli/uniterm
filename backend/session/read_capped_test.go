package session

import (
	"bytes"
	"strings"
	"testing"
)

// Regression (2026-12-12 audit): every remote GetContent path must refuse a
// file larger than the editor cap instead of buffering whatever the remote
// endpoint declares (F-05b7a43870, F-17fe4bbaf9, F-d16d79b237,
// F-de364745e1, F-c0149ad603).
func TestReadAllCapped(t *testing.T) {
	small := bytes.Repeat([]byte("a"), 1024)
	got, err := readAllCapped(bytes.NewReader(small), int64(len(small)), "remote file")
	if err != nil {
		t.Fatalf("readAllCapped(small): %v", err)
	}
	if !bytes.Equal(got, small) {
		t.Fatalf("readAllCapped returned %d bytes, want %d", len(got), len(small))
	}

	// One byte over the limit is refused, and the read stops at limit+1 so a
	// hostile stream cannot force an unbounded allocation first.
	over := bytes.Repeat([]byte("a"), 2048)
	_, err = readAllCapped(bytes.NewReader(over), 1024, "remote file")
	if err == nil {
		t.Fatal("readAllCapped accepted a stream over the limit")
	}
	if !strings.Contains(err.Error(), "too large") || !strings.Contains(err.Error(), "download it instead") {
		t.Fatalf("unexpected error text: %v", err)
	}

	// A zero limit falls back to the editor cap rather than meaning "unbounded".
	if _, err := readAllCapped(bytes.NewReader(small), 0, "remote file"); err != nil {
		t.Fatalf("readAllCapped(default limit): %v", err)
	}
}
