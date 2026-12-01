package session

import (
	"net/http"
	"testing"
	"time"
)

// TestNewWSProxyServer_HasReadHeaderBound pins S-10: rdp_session.go and
// vnc_proxy.go used http.Serve, which is an http.Server with no deadlines at
// all. The bound itself is invisible at runtime, so assert it here.
func TestNewWSProxyServer_HasReadHeaderBound(t *testing.T) {
	mux := http.NewServeMux()
	srv := newWSProxyServer(mux)

	if srv.Handler != mux {
		t.Fatal("handler was not installed")
	}
	if srv.ReadHeaderTimeout != wsProxyReadHeaderTimeout {
		t.Errorf("ReadHeaderTimeout = %v, want %v", srv.ReadHeaderTimeout, wsProxyReadHeaderTimeout)
	}
	if srv.ReadHeaderTimeout <= 0 || srv.ReadHeaderTimeout > 30*time.Second {
		t.Errorf("ReadHeaderTimeout = %v, want a small positive bound", srv.ReadHeaderTimeout)
	}
	if srv.WriteTimeout != 0 {
		t.Errorf("WriteTimeout = %v, want 0 (upgraded connections are hijacked)", srv.WriteTimeout)
	}
}
