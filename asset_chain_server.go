//go:build server

package main

import (
	"crypto/subtle"
	"net/http"
	"os"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// assetChainMiddleware authenticates every request the Wails asset/runtime
// chain handles — static assets AND the App binding RPC — against the
// per-worker token the gateway injects on every proxied request.
//
// /api/web already carried that check, but the assets and the binding
// endpoints on the same listener did not: any process that could reach the
// worker's loopback port (a sibling tenant inside the shared deployment
// container) could invoke arbitrary App methods with that tenant's authority
// (X-e43059a017). The gateway's reverse proxy sets the header with Set(), so a
// client-supplied value cannot smuggle past it.
//
// Remaining gap, documented in docs/dev/2026-12-12-security-audit-remediation.md:
// /health, /wails/custom.js, /wails/events and /wails/stream/ws are served by
// the Wails server's own mux routes, ahead of this chain, so a loopback peer
// can still read the event stream. Closing that needs a request-level hook in
// the Wails fork.
func assetChainMiddleware() application.Middleware {
	return func(next http.Handler) http.Handler {
		want := os.Getenv("UNITERM_WORKER_TOKEN")
		if want == "" {
			// Desktop-style local run of the server build (no gateway): nothing
			// to authenticate against, and refusing everything would make the
			// build unusable outside the gateway.
			return next
		}
		wantBytes := []byte(want)
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			got := r.Header.Get("X-Uniterm-Worker-Token")
			if subtle.ConstantTimeCompare([]byte(got), wantBytes) != 1 {
				http.Error(w, "Forbidden", http.StatusForbidden)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
