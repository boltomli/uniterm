//go:build server

package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// Regression (2026-12-12 audit X-e43059a017): in the server build the Wails
// asset/runtime chain serves both the static assets and the App binding RPC, so
// the per-worker token the gateway injects must be required there — a sibling
// tenant that reaches the worker's loopback port must not be able to invoke
// bindings.
func TestAssetChainMiddlewareRequiresWorkerToken(t *testing.T) {
	t.Setenv("UNITERM_WORKER_TOKEN", "worker-secret")

	reached := false
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		reached = true
		w.WriteHeader(http.StatusOK)
	})
	mw := assetChainMiddleware()
	handler := application.ChainMiddleware(mw)(next)

	// No token → 403 and the chain never runs.
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest("POST", "/wails/runtime", nil))
	if rec.Code != http.StatusForbidden || reached {
		t.Fatalf("unauthenticated request: status=%d reached=%v, want 403 and no chain", rec.Code, reached)
	}

	// Wrong token → 403.
	req := httptest.NewRequest("POST", "/wails/runtime", nil)
	req.Header.Set("X-Uniterm-Worker-Token", "guess")
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden || reached {
		t.Fatalf("wrong token: status=%d reached=%v, want 403 and no chain", rec.Code, reached)
	}

	// Correct token (what the gateway injects) → the chain runs.
	req = httptest.NewRequest("POST", "/wails/runtime", nil)
	req.Header.Set("X-Uniterm-Worker-Token", "worker-secret")
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !reached {
		t.Fatalf("authenticated request: status=%d reached=%v, want 200 and chain reached", rec.Code, reached)
	}

	// Without a gateway (no token configured) the chain stays open, so a
	// standalone server build keeps working.
	if err := os.Unsetenv("UNITERM_WORKER_TOKEN"); err != nil {
		t.Fatal(err)
	}
	reached = false
	rec = httptest.NewRecorder()
	application.ChainMiddleware(assetChainMiddleware())(next).ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	if rec.Code != http.StatusOK || !reached {
		t.Fatalf("standalone run: status=%d reached=%v, want 200 and chain reached", rec.Code, reached)
	}
}

// guard the import: the middleware must keep returning a chainable Middleware.
var _ application.Middleware = assetChainMiddleware()
