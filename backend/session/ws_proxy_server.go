package session

import (
	"net/http"
	"time"
)

// wsProxyReadHeaderTimeout bounds how long a client may take to send request
// headers to a local WebSocket proxy listener (RDP/VNC/SPICE backends, S-10).
const wsProxyReadHeaderTimeout = 5 * time.Second

// newWSProxyServer builds the http.Server behind a local WebSocket proxy
// listener. Those listeners bind 127.0.0.1:0 and every route is guarded by a
// per-session path token, so the exposure is a local process instead of the
// network — but a read-header bound still keeps a half-open local connection
// from parking a goroutine and a read buffer for as long as it likes, and
// spice_proxy.go already set one before the RDP/VNC proxies did.
//
// WriteTimeout stays 0: once the connection is upgraded to WebSocket it is
// hijacked, and pre-upgrade response writes are tiny.
func newWSProxyServer(mux *http.ServeMux) *http.Server {
	return &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: wsProxyReadHeaderTimeout,
	}
}
