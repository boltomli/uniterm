package utils

import "testing"

// Regression (2026-12-12 audit F-b718622fa8 / F-da7ba6986d): a remote stream
// must not grow a capture buffer without bound.
func TestCappedBuffer(t *testing.T) {
	c := NewCappedBuffer(4)
	if _, err := c.Write([]byte("abcd")); err != nil {
		t.Fatalf("write at the limit: %v", err)
	}
	if _, err := c.Write([]byte("e")); err != ErrCappedBufferExceeded {
		t.Fatalf("write past the limit error = %v, want ErrCappedBufferExceeded", err)
	}
	if c.String() != "abcd" || c.Len() != 4 {
		t.Fatalf("buffer = %q (len %d)", c.String(), c.Len())
	}
}
