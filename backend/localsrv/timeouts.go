package localsrv

import (
	"net/http"
	"time"
)

// The listeners in this package bind all interfaces on purpose (see
// bindhost.go): they exist to serve peers on the LAN. Every one of them is
// therefore reachable by a host we do not control, so each carries the same
// header/idle bounds the MCP server already sets (see backend/mcp/server.go):
// a peer that opens a connection and never finishes its request headers must
// not be able to park a goroutine and a goroutine's buffer forever.
//
// WriteTimeout is deliberately left at 0. File transfers, S3 GET/PUT streams
// and directory listings of large trees all legitimately outlive any fixed
// budget; the read-side bounds are what defeat Slowloris.
const (
	localReadHeaderTimeout = 5 * time.Second
	localIdleTimeout       = 120 * time.Second
	localMaxHeaderBytes    = 1 << 20 // 1 MiB of request headers is already absurd
)

// newLocalHTTPServer builds the *http.Server for a local service listener.
// The caller keeps owning the listener (listen() / Serve(ln)) so the manager
// can still shut the service down through its own context.
func newLocalHTTPServer(addr string, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: localReadHeaderTimeout,
		IdleTimeout:       localIdleTimeout,
		MaxHeaderBytes:    localMaxHeaderBytes,
	}
}
