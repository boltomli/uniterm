package session

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// withTestRDPPins points the RDP certificate pin store at a temp file.
func withTestRDPPins(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "rdp_certs.json")
	old := rdpPinPath
	rdpPinPath = func() (string, error) { return path, nil }
	t.Cleanup(func() { rdpPinPath = old })
	t.Setenv(rdpPinDisableEnv, "")
	return path
}

// TestRDPCertPinTOFU covers first-use pinning and change detection.
func TestRDPCertPinTOFU(t *testing.T) {
	path := withTestRDPPins(t)

	certA := []byte("certificate-A")
	certB := []byte("certificate-B")
	const target = "rdp.example.com:3389"

	if err := checkRDPCertPin(target, certA); err != nil {
		t.Fatalf("first connection should pin: %v", err)
	}
	if err := checkRDPCertPin(target, certA); err != nil {
		t.Fatalf("unchanged certificate should be accepted: %v", err)
	}
	if err := checkRDPCertPin(target, certB); err == nil {
		t.Fatal("changed certificate was accepted")
	}
	// Another target pins independently.
	if err := checkRDPCertPin("other.example.com:3389", certB); err != nil {
		t.Fatalf("second target should pin independently: %v", err)
	}
	// Loopback is exempt (direct or through an authenticated SSH tunnel).
	if err := checkRDPCertPin("127.0.0.1:3389", certB); err != nil {
		t.Fatalf("loopback target must not be pinned: %v", err)
	}
	if err := checkRDPCertPin("localhost:3389", certA); err != nil {
		t.Fatalf("localhost target must not be pinned: %v", err)
	}

	fi, err := os.Stat(path)
	if err != nil {
		t.Fatalf("pin file missing: %v", err)
	}
	// Windows has no POSIX permission bits (Go reports 0666 for any writable
	// file); the 0600 mode matters on Unix and is asserted there.
	if runtime.GOOS != "windows" {
		if perm := fi.Mode().Perm(); perm != 0o600 {
			t.Fatalf("pin file mode = %o, want 600", perm)
		}
	}
}

// TestRDPCertPinCorruptFileFailsClosed makes sure a damaged pin file cannot be
// used to silently reset trust.
func TestRDPCertPinCorruptFileFailsClosed(t *testing.T) {
	path := withTestRDPPins(t)
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := checkRDPCertPin("rdp.example.com:3389", []byte("cert")); err == nil {
		t.Fatal("corrupt pin file was ignored instead of failing closed")
	}
}

// TestRDPCertPinDisableEscalation documents the explicit escape hatch.
func TestRDPCertPinDisableEscalation(t *testing.T) {
	withTestRDPPins(t)
	t.Setenv(rdpPinDisableEnv, "1")
	if err := checkRDPCertPin("rdp.example.com:3389", []byte("cert-A")); err != nil {
		t.Fatalf("pin with disable env: %v", err)
	}
	if err := checkRDPCertPin("rdp.example.com:3389", []byte("cert-B")); err != nil {
		t.Fatalf("pin mismatch must be ignored when pinning is disabled: %v", err)
	}
}

// TestRDPCertPinFailsClosedOnIOPaths 回归 F-2d45d2cdf7：pin 文件定位失败、存在
// 但读不出来、或首次 pin 写不进去时，必须拒绝连接而不是「继续但不 pin」
// （旧实现会静默降级为 accept-anything）。
func TestRDPCertPinFailsClosedOnIOPaths(t *testing.T) {
	const target = "rdp.example.com:3389"

	// (a) pin 路径无法定位。
	withTestRDPPins(t)
	rdpPinPath = func() (string, error) { return "", os.ErrPermission }
	if err := checkRDPCertPin(target, []byte("cert-A")); err == nil {
		t.Fatal("unresolvable pin path was accepted instead of failing closed")
	}

	// (b) pin 文件存在但读不出来（父路径是普通文件）。
	dir := t.TempDir()
	blocker := filepath.Join(dir, "blocker")
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	rdpPinPath = func() (string, error) { return filepath.Join(blocker, "rdp_certs.json"), nil }
	if err := checkRDPCertPin(target, []byte("cert-A")); err == nil {
		t.Fatal("unreadable pin file was ignored instead of failing closed")
	}

	// (c) 首次 pin 写不进去。
	missingDir := filepath.Join(dir, "nope", "rdp_certs.json")
	rdpPinPath = func() (string, error) { return missingDir, nil }
	if err := os.Chmod(dir, 0o500); err == nil {
		defer os.Chmod(dir, 0o700) //nolint:errcheck
		if err := checkRDPCertPin(target, []byte("cert-A")); err == nil && runtime.GOOS != "windows" {
			t.Fatal("unpersistable first pin was accepted instead of failing closed")
		}
	}
}
