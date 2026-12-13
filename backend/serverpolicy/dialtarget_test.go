package serverpolicy

import "testing"

// Regression (2026-12-12 audit X-0484996c73 / X-f0985f8e82): a tenant session
// must not be able to dial the container loopback, where every tenant worker's
// HTTP surface listens.
func TestCheckDialTargetRejectsLoopback(t *testing.T) {
	bad := []string{"127.0.0.1", "127.0.12.34", "::1", "[::1]", "localhost", "LOCALHOST", "app.localhost", "0.0.0.0", "::"}
	for _, h := range bad {
		if err := CheckDialTarget(h); err == nil {
			t.Errorf("CheckDialTarget(%q) accepted a loopback/unspecified target", h)
		}
	}
	good := []string{"", "10.0.0.5", "appliance.lan", "2001:db8::1", "[2001:db8::1]", "127.0.0.1.example.com", "myhost.localhost.example"}
	for _, h := range good {
		if err := CheckDialTarget(h); err != nil {
			t.Errorf("CheckDialTarget(%q) rejected a remote target: %v", h, err)
		}
	}
}
