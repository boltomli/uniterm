package copilot

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

// fakeTransport answers the two device-flow calls BeginSignIn makes.
type fakeTransport struct {
	status int
	body   string
}

func (f fakeTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	body := f.body
	if body == "" {
		body = `{"device_code":"dc-secret","user_code":"ABCD-EFGH",` +
			`"verification_uri":"https://github.com/login/device",` +
			`"expires_in":900,"interval":5}`
	}
	status := f.status
	if status == 0 {
		status = http.StatusOK
	}
	return &http.Response{
		StatusCode: status,
		Body:       io.NopCloser(strings.NewReader(body)),
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Request:    req,
	}, nil
}

func newFlowManager(t *testing.T) *Manager {
	t.Helper()
	return NewManager(nil, &http.Client{Transport: fakeTransport{}}, nil)
}

// A device flow that is never completed must not stay usable forever: the
// device code is a live secret sitting in memory.
func TestExpiredPendingLoginIsPruned(t *testing.T) {
	m := newFlowManager(t)
	now := time.Now()
	m.pendingLogin["stale"] = &pendingFlow{deviceCode: "dc", expiresAt: now.Add(-time.Second)}
	m.pendingLogin["live"] = &pendingFlow{deviceCode: "dc", expiresAt: now.Add(time.Minute)}

	m.mu.Lock()
	m.prunePendingLoginsLocked(now)
	remaining := len(m.pendingLogin)
	hasLive := m.pendingLogin["live"] != nil
	m.mu.Unlock()

	if remaining != 1 || !hasLive {
		t.Fatalf("prune kept %d flows (live present: %v), want only the live one", remaining, hasLive)
	}
}

// CompleteSignIn must reject an expired flow instead of polling GitHub with a
// stale device code.
func TestCompleteSignInRejectsExpiredFlow(t *testing.T) {
	m := newFlowManager(t)
	m.pendingLogin["stale"] = &pendingFlow{
		deviceCode: "dc",
		interval:   5,
		expiresAt:  time.Now().Add(-time.Minute),
	}
	if _, err := m.CompleteSignIn(context.Background(), "stale"); err == nil {
		t.Fatal("an expired flow must not be completed")
	}
	m.mu.Lock()
	_, stillThere := m.pendingLogin["stale"]
	m.mu.Unlock()
	if stillThere {
		t.Fatal("an expired flow must be dropped once it is rejected")
	}
}

// A hostile renderer must not be able to pin unbounded device codes in memory.
func TestBeginSignInCapsPendingFlows(t *testing.T) {
	m := newFlowManager(t)
	for i := 0; i < maxPendingLogins; i++ {
		if _, err := m.BeginSignIn(context.Background()); err != nil {
			t.Fatalf("flow %d: %v", i, err)
		}
	}
	_, err := m.BeginSignIn(context.Background())
	if err == nil {
		t.Fatal("BeginSignIn must refuse once the pending-flow cap is reached")
	}
	// The error must stay generic — no flow id / device code echoed back.
	if strings.Contains(err.Error(), "dc-secret") {
		t.Fatalf("error leaks the device code: %v", err)
	}
}

// The TTL is clamped so a bogus expires_in cannot pin a flow open.
func TestLoginTTLIsClamped(t *testing.T) {
	if got := time.Until(loginTTL(0)); got > defaultLoginTTL+time.Second {
		t.Fatalf("default TTL too long: %v", got)
	}
	huge := time.Until(loginTTL(1 << 40))
	if huge > maxLoginTTL+time.Second {
		t.Fatalf("TTL not clamped: %v", huge)
	}
	if huge <= 0 {
		t.Fatalf("TTL must stay positive: %v", huge)
	}
}

// A failed device-flow request must not leave a reserved slot behind.
func TestBeginSignInFailureKeepsNoFlow(t *testing.T) {
	m := NewManager(nil, &http.Client{Transport: fakeTransport{status: http.StatusInternalServerError, body: `{}`}}, nil)
	if _, err := m.BeginSignIn(context.Background()); err == nil {
		t.Fatal("a non-2xx device-flow response must fail")
	}
	m.mu.Lock()
	n := len(m.pendingLogin)
	m.mu.Unlock()
	if n != 0 {
		t.Fatalf("failed sign-in left %d pending flows", n)
	}
}
