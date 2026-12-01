package main

import (
	"os"
	"path/filepath"
	"testing"
)

// TestMain sandboxes os.UserConfigDir (APPDATA on Windows, XDG_CONFIG_HOME
// on Linux) and the home directory for the whole package run.
//
// Regression guard for a real incident: SetDataDir → store.WriteBootstrap
// resolves the REAL user config dir to persist the data-dir pointer, and a
// test reaching that path used to overwrite the developer's live pointer
// with a t.TempDir() location (2026-10-13: %APPDATA%\uniTerm\
// bootstrap.json\bootstrap.json ended up pointing at ...\Temp\
// TestSetDataDir_MigrateToSelfRefuses… — every non-portable exe then
// started in FirstRun with the real data dir out of reach). The current
// SetDataDir refusal order keeps tests away from WriteBootstrap; this
// sandbox makes that a property of the harness instead of a property of
// the code under test.
//
// The full package suite passes with the redirect in place (verified both
// with an external APPDATA override and with this TestMain); tests that
// need a specific location still t.Setenv on top of it.
//
// HOME/USERPROFILE are sandboxed for the same reason as the config dir: the
// SSH-backed tests here reach the TOFU path, which records
// `[127.0.0.1]:<ephemeral port>` pins into ~/.uniterm/known_hosts. Those pins
// accumulate in the developer's live file and then collide across runs (a
// reused port presents a different key), which surfaces as a bogus
// "host key changed — possible MITM" failure. backend/session/session_main_test.go
// does the same for its package.
func TestMain(m *testing.M) {
	sandbox, err := os.MkdirTemp("", "uniterm-test-config")
	if err != nil {
		panic("cannot create config sandbox: " + err.Error())
	}
	home, err := os.MkdirTemp("", "uniterm-test-home")
	if err != nil {
		panic("cannot create home sandbox: " + err.Error())
	}
	os.Setenv("APPDATA", sandbox)
	os.Setenv("XDG_CONFIG_HOME", filepath.Join(sandbox, "xdg"))
	os.Setenv("HOME", home)        // unix
	os.Setenv("USERPROFILE", home) // windows
	code := m.Run()
	os.RemoveAll(sandbox)
	os.RemoveAll(home)
	os.Exit(code)
}
