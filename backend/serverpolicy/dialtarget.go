package serverpolicy

import (
	"fmt"
	"net"
	"strings"
)

// CheckDialTarget refuses a tenant session whose target is a loopback address.
//
// Every tenant worker in the shipped deployment runs as a sibling process on
// the same container network namespace, and each worker's Wails HTTP server
// (assets + App bindings) listens on 127.0.0.1:<port>. A tenant that can open
// an outbound session — or a port scan — to a loopback address can therefore
// reach a neighbouring tenant's worker and drive its bindings with that
// tenant's authority (X-0484996c73, X-f0985f8e82). Legitimate remote targets in
// that deployment are never loopback: loopback means the worker host itself.
//
// The check is a vocabulary check on the address the operator typed; a name
// that resolves to 127.0.0.1 is out of scope here (the deployment relies on the
// gateway for tenant isolation, see docs/dev — this is defence in depth, not
// the boundary).
func CheckDialTarget(host string) error {
	h := strings.TrimSpace(host)
	if h == "" {
		return nil
	}
	// Strip a bracketed IPv6 literal or a trailing zone.
	if strings.HasPrefix(h, "[") {
		if i := strings.Index(h, "]"); i > 0 {
			h = h[1:i]
		}
	}
	if i := strings.IndexByte(h, '%'); i > 0 {
		h = h[:i]
	}
	lower := strings.ToLower(h)
	if lower == "localhost" || strings.HasSuffix(lower, ".localhost") {
		return deniedTarget(host)
	}
	if ip := net.ParseIP(h); ip != nil {
		if ip.IsLoopback() || ip.IsUnspecified() {
			return deniedTarget(host)
		}
	}
	return nil
}

func deniedTarget(host string) error {
	return fmt.Errorf("%w: a server-mode tenant session may not target the worker host's own loopback address %q", ErrDenied, host)
}
