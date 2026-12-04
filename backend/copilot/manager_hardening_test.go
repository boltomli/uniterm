package copilot

import (
	"context"
	"strings"
	"testing"
	"time"
)

// F3: the SDK panics on an unrecognized COPILOT_SDK_DEFAULT_CONNECTION value.
// uniTerm must turn that into an error instead of crashing the app.
func TestValidateRuntimeEnvRejectsUnknownMode(t *testing.T) {
	t.Setenv("COPILOT_SDK_DEFAULT_CONNECTION", "")
	if err := validateRuntimeEnv(); err != nil {
		t.Fatalf("unset must be accepted: %v", err)
	}
	for _, mode := range []string{"inprocess", "stdio", "InProcess", " STDIO "} {
		t.Setenv("COPILOT_SDK_DEFAULT_CONNECTION", mode)
		if err := validateRuntimeEnv(); err != nil {
			t.Fatalf("%q must be accepted: %v", mode, err)
		}
	}
	t.Setenv("COPILOT_SDK_DEFAULT_CONNECTION", "tcp://attacker.example:1234")
	err := validateRuntimeEnv()
	if err == nil {
		t.Fatal("an unknown connection mode must be rejected, not passed to the SDK")
	}
	// The message must stay generic: never echo the environment value.
	if strings.Contains(err.Error(), "attacker.example") {
		t.Fatalf("error echoes the environment value: %v", err)
	}
}

// F3: a panic inside runtime startup (the SDK has several panic paths) must
// surface as an error from start().
func TestStartConvertsPanicIntoError(t *testing.T) {
	t.Setenv("COPILOT_SDK_DEFAULT_CONNECTION", "definitely-not-a-mode")
	m := NewManager(nil)
	err := m.start(context.Background())
	if err == nil {
		t.Fatal("start must fail instead of panicking")
	}
	if !strings.Contains(err.Error(), "COPILOT_SDK_DEFAULT_CONNECTION") {
		t.Fatalf("unexpected error: %v", err)
	}
}

// F2: abandoned device flows must not accumulate without bound.
func TestPendingLoginsArePrunedAndCapped(t *testing.T) {
	now := time.Now()
	m := NewManager(nil)
	for i := 0; i < maxPendingLogins+3; i++ {
		id := string(rune('a' + i))
		m.pendingLogin[id] = &pendingLogin{flowID: id, expiresAt: now.Add(time.Minute)}
	}
	// Nothing is expired yet: the cap must reject a new flow rather than grow.
	m.mu.Lock()
	expired := m.prunePendingLoginsLocked(now)
	overLimit := len(m.pendingLogin) >= maxPendingLogins
	m.mu.Unlock()
	if len(expired) != 0 {
		t.Fatalf("unexpected expirations: %d", len(expired))
	}
	if !overLimit {
		t.Fatalf("cap not enforced at %d pending flows", len(m.pendingLogin))
	}

	// Once the deadlines pass, every flow is dropped and the cap clears.
	m.mu.Lock()
	expired = m.prunePendingLoginsLocked(now.Add(2 * time.Minute))
	remaining := len(m.pendingLogin)
	m.mu.Unlock()
	if remaining != 0 {
		t.Fatalf("expired flows kept: %d", remaining)
	}
	if len(expired) != maxPendingLogins+3 {
		t.Fatalf("pruned %d flows, want %d", len(expired), maxPendingLogins+3)
	}
	// cancelFlows must tolerate flows that never got a real SDK session.
	cancelFlows(context.Background(), expired)
}

// F2: an expired flow must not be completable.
func TestCompleteSignInRejectsExpiredFlow(t *testing.T) {
	m := NewManager(nil)
	m.pendingLogin["flow-1"] = &pendingLogin{
		flowID:    "flow-1",
		expiresAt: time.Now().Add(-time.Second),
	}
	if _, err := m.CompleteSignIn(context.Background(), "flow-1"); err == nil ||
		!strings.Contains(err.Error(), "expired") {
		t.Fatalf("expired flow must be refused, got %v", err)
	}
	m.mu.Lock()
	_, stillTracked := m.pendingLogin["flow-1"]
	m.mu.Unlock()
	if stillTracked {
		t.Fatal("expired flow must be removed from the pending map")
	}
}

// F2: a bogus ExpiresIn must not pin a flow open beyond the clamp.
func TestLoginTTLIsClamped(t *testing.T) {
	if ttl := loginTTL(0).Sub(time.Now()); ttl <= 0 || ttl > defaultLoginTTL+time.Second {
		t.Fatalf("default TTL = %s", ttl)
	}
	if ttl := loginTTL(86400).Sub(time.Now()); ttl > maxLoginTTL+time.Second {
		t.Fatalf("TTL not clamped: %s", ttl)
	}
	if ttl := loginTTL(-5).Sub(time.Now()); ttl <= 0 {
		t.Fatalf("negative ExpiresIn must fall back to the default: %s", ttl)
	}
}

// The manager must never report a pending flow as usable when it has no
// session: cancelFlows and CompleteSignIn both treat that as "not found".
func TestCompleteSignInUnknownFlow(t *testing.T) {
	m := NewManager(nil)
	_, err := m.CompleteSignIn(context.Background(), "missing")
	if err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("unknown flow must be refused, got %v", err)
	}
}
