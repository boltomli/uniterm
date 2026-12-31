package session

import (
	"sync"
	"unicode/utf8"

	"golang.org/x/text/transform"
)

// inputEncoder converts outgoing user input from UTF-8 to the session's
// configured character encoding (GBK, Big5, Shift-JIS, …).
//
// It replaces seven per-session copies of encodeInput (ssh, telnet, tcp,
// serial, local×2, mosh). Those copies fed a zero-length scratch buffer to
// Transform, which always failed with ErrShortDst, so non-ASCII keystrokes
// reached legacy-encoded hosts as raw UTF-8. The mutex serialises set (an
// encoding change from settings) with concurrent writers (keystrokes,
// post-login script, cwd hook), and encode returns a private copy so a later
// call cannot clobber bytes the caller is still writing to the socket.
type inputEncoder struct {
	mu      sync.Mutex
	tr      transform.Transformer // nil = UTF-8 passthrough
	scratch []byte
}

// set installs the transformer; nil selects UTF-8 passthrough.
func (e *inputEncoder) set(tr transform.Transformer) {
	e.mu.Lock()
	e.tr = tr
	e.mu.Unlock()
}

// encode converts data to the configured encoding, or returns it unchanged
// when no encoding is set.
func (e *inputEncoder) encode(data []byte) []byte {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.tr == nil || !utf8.Valid(data) {
		return data
	}
	e.tr.Reset()
	dst := e.grow(len(data) + 16)
	nDst, _, err := e.tr.Transform(dst, data, true)
	for err == transform.ErrShortDst {
		e.tr.Reset()
		dst = e.grow(len(dst) * 2)
		nDst, _, err = e.tr.Transform(dst, data, true)
	}
	if err == nil || err == transform.ErrShortSrc {
		out := make([]byte, nDst)
		copy(out, dst[:nDst])
		return out
	}
	// At least one rune is unsupported by the encoding: convert rune by rune
	// and substitute '?' for each unrepresentable one, so a single emoji in a
	// paste never switches the whole input back to raw UTF-8.
	out := make([]byte, 0, len(data))
	buf := make([]byte, 32)
	for i := 0; i < len(data); {
		_, size := utf8.DecodeRune(data[i:])
		e.tr.Reset()
		n, _, rerr := e.tr.Transform(buf, data[i:i+size], true)
		if rerr == transform.ErrShortDst {
			buf = make([]byte, size*8+32)
			e.tr.Reset()
			n, _, rerr = e.tr.Transform(buf, data[i:i+size], true)
		}
		if rerr == nil {
			out = append(out, buf[:n]...)
		} else {
			out = append(out, '?')
		}
		i += size
	}
	return out
}

// grow returns a scratch buffer with length exactly n.
func (e *inputEncoder) grow(n int) []byte {
	if n <= 0 {
		return e.scratch[:0]
	}
	if cap(e.scratch) < n {
		e.scratch = make([]byte, n)
	} else {
		e.scratch = e.scratch[:n]
	}
	return e.scratch
}
