package main

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"
)

// Regression (2026-12-12 audit X-d5c86588e8): a deleted tenant's session token
// must not authenticate as the account that is later created under the same
// name. Account creation stamps the invalidation boundary, so any token issued
// before it is refused.
func TestRecreatedAccountRejectsOlderSessionToken(t *testing.T) {
	gw := &MultiUserGateway{
		jwtSecret:    []byte("test-secret"),
		sessionEpoch: "epoch-1",
		users:        map[string]UserAccount{},
	}

	// A token issued to the PREVIOUS holder of "alice", one hour old.
	old := gw.signToken(SessionClaims{
		Username: "alice",
		Role:     "user",
		Iat:      time.Now().Add(-time.Hour).Unix(),
		Exp:      time.Now().Add(time.Hour).Unix(),
		Epoch:    gw.sessionEpoch,
	})

	// The admin deletes the account and creates a new one with the same name.
	// Creation stamps PasswordChangedAt (what handleCreateUser does).
	gw.usersMu.Lock()
	gw.users["alice"] = UserAccount{
		Username:          "alice",
		Role:              "user",
		CreatedAt:         time.Now().UTC(),
		PasswordChangedAt: time.Now().UTC(),
	}
	gw.usersMu.Unlock()

	req := httptest.NewRequest("GET", "/api/web", nil)
	req.Header.Set("Authorization", "Bearer "+old)
	if _, err := gw.authenticateRequest(req); err == nil {
		t.Fatal("a token issued before the account was re-created was accepted")
	}

	// A token issued to the new holder is accepted.
	fresh := gw.signToken(SessionClaims{
		Username: "alice",
		Role:     "user",
		Iat:      time.Now().Unix(),
		Exp:      time.Now().Add(time.Hour).Unix(),
		Epoch:    gw.sessionEpoch,
	})
	req2 := httptest.NewRequest("GET", "/api/web", nil)
	req2.Header.Set("Authorization", "Bearer "+fresh)
	if _, err := gw.authenticateRequest(req2); err != nil {
		t.Fatalf("fresh token rejected: %v", err)
	}
}

// Regression (2026-12-12 audit X-396a1e8b9b / X-e18a298a09): logout must revoke
// the token itself, not just clear the cookie — the value stays valid for 24 h
// and is also accepted as an Authorization: Bearer credential.
func TestLogoutRevokesSessionToken(t *testing.T) {
	gw := &MultiUserGateway{
		jwtSecret:    []byte("test-secret"),
		sessionEpoch: "epoch-1",
		users: map[string]UserAccount{
			"alice": {Username: "alice", Role: "user"},
		},
		revoked: map[string]int64{},
	}
	token := gw.signToken(SessionClaims{
		Username: "alice",
		Role:     "user",
		Iat:      time.Now().Unix(),
		Exp:      time.Now().Add(time.Hour).Unix(),
		Epoch:    gw.sessionEpoch,
		Sid:      "sid-logout-1",
	})

	// Valid before logout.
	req := httptest.NewRequest("GET", "/api/web", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	if _, err := gw.authenticateRequest(req); err != nil {
		t.Fatalf("fresh token rejected: %v", err)
	}

	// Logout with the cookie form.
	logoutReq := httptest.NewRequest("POST", "/api/auth/logout", nil)
	logoutReq.AddCookie(&http.Cookie{Name: sessionCookieName, Value: token})
	logoutRec := httptest.NewRecorder()
	gw.handleLogout(logoutRec, logoutReq)
	if logoutRec.Code != 200 {
		t.Fatalf("logout status = %d", logoutRec.Code)
	}

	// The same token is now refused as a Bearer credential and as a cookie.
	req2 := httptest.NewRequest("GET", "/api/web", nil)
	req2.Header.Set("Authorization", "Bearer "+token)
	if _, err := gw.authenticateRequest(req2); err == nil {
		t.Fatal("revoked token still accepted as a Bearer credential")
	}
	req3 := httptest.NewRequest("GET", "/api/web", nil)
	req3.AddCookie(&http.Cookie{Name: sessionCookieName, Value: token})
	if _, err := gw.authenticateRequest(req3); err == nil {
		t.Fatal("revoked token still accepted as a cookie")
	}

	// A different login of the same user keeps working.
	other := gw.signToken(SessionClaims{
		Username: "alice", Role: "user", Iat: time.Now().Unix(),
		Exp: time.Now().Add(time.Hour).Unix(), Epoch: gw.sessionEpoch, Sid: "sid-other",
	})
	req4 := httptest.NewRequest("GET", "/api/web", nil)
	req4.Header.Set("Authorization", "Bearer "+other)
	if _, err := gw.authenticateRequest(req4); err != nil {
		t.Fatalf("other session rejected: %v", err)
	}

	// Revocation entries expire with the token (bounded memory).
	gw.revokeSession("sid-past", time.Now().Add(-time.Hour).Unix())
	if gw.sessionRevoked("sid-past") {
		t.Fatal("an expired revocation entry still blocks the session id")
	}
}

// Regression (2026-12-12 audit X-ad580d3cfb): deleting a tenant must drop the
// cached login password, because in server mode that password IS the vault
// master password — a later account of the same name would otherwise spawn a
// worker that unlocks the deleted tenant's credential vault.
func TestDeleteUserDropsCachedPassword(t *testing.T) {
	gw := &MultiUserGateway{
		dataRoot:  t.TempDir(),
		usersFile: filepath.Join(t.TempDir(), "users.json"),
		users: map[string]UserAccount{
			"admin": {Username: "admin", Role: "admin"},
			"alice": {Username: "alice", Role: "user"},
		},
		passwords: map[string]string{"alice": "tenant-master-password"},
		workers:   map[string]*WorkerInstance{},
		usedPorts: map[int]bool{},
	}

	req := httptest.NewRequest("DELETE", "/api/auth/users/alice", nil)
	rec := httptest.NewRecorder()
	gw.handleDeleteUser(rec, req, &SessionClaims{Username: "admin", Role: "admin"})
	if rec.Code != 200 {
		t.Fatalf("delete status = %d: %s", rec.Code, rec.Body.String())
	}
	if _, ok := gw.users["alice"]; ok {
		t.Fatal("user record survived the delete")
	}
	if pw, ok := gw.passwords["alice"]; ok {
		t.Fatalf("cached login password survived the delete: %q", pw)
	}
}
