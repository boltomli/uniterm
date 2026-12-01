package localsrv

import (
	"net/http"
	"testing"
	"time"
)

// TestNewLocalHTTPServer_HasReadAndIdleBounds pins the Slowloris bounds (S-04)
// on the shared constructor used by the HTTP and S3 listeners. A regression
// here is silent at runtime — the servers keep working, they just stop
// shedding half-open connections — so the values are asserted directly.
func TestNewLocalHTTPServer_HasReadAndIdleBounds(t *testing.T) {
	h := http.NewServeMux()
	srv := newLocalHTTPServer("127.0.0.1:0", h)

	if srv.Handler == nil {
		t.Fatal("handler was not installed")
	}
	if srv.ReadHeaderTimeout != localReadHeaderTimeout {
		t.Errorf("ReadHeaderTimeout = %v, want %v", srv.ReadHeaderTimeout, localReadHeaderTimeout)
	}
	if srv.ReadHeaderTimeout <= 0 || srv.ReadHeaderTimeout > 30*time.Second {
		t.Errorf("ReadHeaderTimeout = %v, want a small positive bound", srv.ReadHeaderTimeout)
	}
	if srv.IdleTimeout != localIdleTimeout {
		t.Errorf("IdleTimeout = %v, want %v", srv.IdleTimeout, localIdleTimeout)
	}
	if srv.MaxHeaderBytes != localMaxHeaderBytes {
		t.Errorf("MaxHeaderBytes = %d, want %d", srv.MaxHeaderBytes, localMaxHeaderBytes)
	}
	// A write deadline would truncate large file transfers and S3 streams.
	if srv.WriteTimeout != 0 {
		t.Errorf("WriteTimeout = %v, want 0 (unbounded transfers)", srv.WriteTimeout)
	}
}
