package main

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// newBodyLimitTestGateway builds a gateway with a throwaway data root, so the
// tests below never touch the real /data tree.
func newBodyLimitTestGateway(t *testing.T) *MultiUserGateway {
	t.Helper()
	t.Setenv("UNITERM_ADMIN_PASSWORD", "test-admin-password")
	t.Setenv("UNITERM_ADMIN_USER", "admin")
	unsetenv(t, "UNITERM_COOKIE_SECURE")
	gw, err := NewMultiUserGateway(t.TempDir(), "", time.Hour)
	if err != nil {
		t.Fatalf("NewMultiUserGateway: %v", err)
	}
	return gw
}

// TestGatewayRejectsOversizedAuthBody covers S-08: /api/auth/* decodes JSON
// straight off r.Body, so an unbounded body would be read in full before the
// decoder rejected it. Oversized bodies are refused at the router.
func TestGatewayRejectsOversizedAuthBody(t *testing.T) {
	gw := newBodyLimitTestGateway(t)

	// A well-formed JSON object that is simply too large (a 128 KiB password).
	body := `{"username":"admin","password":"` + strings.Repeat("a", 128<<10) + `"}`
	req := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	gw.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("oversized login body: status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
	// It must fail on the size bound, not on the credentials.
	if strings.Contains(rec.Body.String(), "invalid_credentials") {
		t.Fatalf("body was decoded despite the size limit: %s", rec.Body.String())
	}
}

// TestGatewayAcceptsNormalAuthBody keeps the happy path: a small body reaches
// the credential check and is answered with the usual 401.
func TestGatewayAcceptsNormalAuthBody(t *testing.T) {
	gw := newBodyLimitTestGateway(t)

	body := `{"username":"definitely-not-a-user","password":"whatever"}`
	req := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	gw.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("normal login body: status = %d, want 401 (%s)", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "invalid_credentials") {
		t.Fatalf("expected a credential rejection, got: %s", rec.Body.String())
	}
}

// TestGatewayDoesNotBoundWorkerProxyBodies pins the exclusion: /api/web/* streams
// file uploads to the per-user worker, so it must not inherit the 64 KiB cap.
func TestGatewayDoesNotBoundWorkerProxyBodies(t *testing.T) {
	payload := bytes.Repeat([]byte("x"), maxGatewayJSONBody*2)
	r := httptest.NewRequest(http.MethodPost, "/api/web/files/upload", bytes.NewReader(payload))
	w := httptest.NewRecorder()

	boundGatewayBody(w, r)

	// The body must still be readable in full: a MaxBytesReader would have
	// errored after maxGatewayJSONBody bytes.
	got, err := io.ReadAll(r.Body)
	if err != nil {
		t.Fatalf("worker-proxy body was truncated: %v", err)
	}
	if len(got) != len(payload) {
		t.Fatalf("worker-proxy body truncated to %d of %d bytes", len(got), len(payload))
	}
}

// TestBoundGatewayBodyBoundsAuthRoutes is the positive half of the exclusion
// test: the auth routes really do get the cap.
func TestBoundGatewayBodyBoundsAuthRoutes(t *testing.T) {
	payload := bytes.Repeat([]byte("x"), maxGatewayJSONBody*2)
	r := httptest.NewRequest(http.MethodPost, "/api/auth/password", bytes.NewReader(payload))
	w := httptest.NewRecorder()

	boundGatewayBody(w, r)

	if _, err := io.ReadAll(r.Body); err == nil {
		t.Fatal("auth body larger than the limit was accepted")
	}
}
