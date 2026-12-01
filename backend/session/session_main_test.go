package session

import (
	"os"
	"testing"
)

// TestMain sandboxes the home directory for the whole package run.
//
// Regression guard for real, accumulated damage: the SSH tests bind ephemeral
// ports on 127.0.0.1 and let the TOFU path record their host keys, so every
// `go test ./backend/session` appended dozens of `[127.0.0.1]:<port>` pins to
// the developer's live ~/.uniterm/known_hosts (547 entries when this was
// written). Ephemeral ports get reused across runs with different keys, so
// tests then failed with "host key for 127.0.0.1:<port> changed — possible
// MITM", which looked like flakiness and was really test pollution.
//
// Same shape as main_test.go's config sandbox: tests that need a specific
// location still t.Setenv on top of this one.
func TestMain(m *testing.M) {
	home, err := os.MkdirTemp("", "uniterm-test-home")
	if err != nil {
		panic("cannot create home sandbox: " + err.Error())
	}
	os.Setenv("HOME", home)        // unix
	os.Setenv("USERPROFILE", home) // windows
	code := m.Run()
	os.RemoveAll(home)
	os.Exit(code)
}
