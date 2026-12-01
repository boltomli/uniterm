package localsrv

import (
	"os"
	"path/filepath"
	"testing"
)

// S-11: ftpSafe used to check the caller's path and then hand it back
// unchanged, so every os.Open/os.Create re-walked the links at open time and a
// symlink planted inside the served root in between escaped containment.
// ftpResolve returns the resolved path, and these tests pin that contract.
func TestFTPResolve_ReturnsTheResolvedPath(t *testing.T) {
	root := t.TempDir()
	real := filepath.Join(root, "real")
	if err := os.MkdirAll(real, 0o755); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(real, "file.txt")
	if err := os.WriteFile(target, []byte("inside"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "link.txt")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("cannot create symlink on this platform: %v", err)
	}

	resolved, err := ftpResolve(root, link)
	if err != nil {
		t.Fatalf("ftpResolve(link): %v", err)
	}
	if resolved == link {
		t.Fatal("ftpResolve returned the symlink itself; callers would re-walk it on open")
	}
	if want, _ := filepath.EvalSymlinks(target); resolved != want {
		t.Fatalf("ftpResolve = %q, want %q", resolved, want)
	}
}

func TestFTPResolve_RejectsEscapingSymlink(t *testing.T) {
	root := t.TempDir()
	outsideDir := t.TempDir()
	outside := filepath.Join(outsideDir, "outside.txt")
	if err := os.WriteFile(outside, []byte("OUTSIDE"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "escape.txt")
	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("cannot create symlink on this platform: %v", err)
	}

	if resolved, err := ftpResolve(root, link); err == nil {
		t.Fatalf("ftpResolve followed an escaping symlink to %q", resolved)
	}
}

func TestFTPResolve_RejectsTraversalAndAllowsRoot(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(filepath.Dir(root), "sibling.txt")
	if err := os.WriteFile(outside, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := ftpResolve(root, filepath.Join(root, "..", filepath.Base(outside))); err == nil {
		t.Fatal("ftpResolve accepted a path escaping the root")
	}
	// The root itself stays reachable: FTP clients land there on login.
	resolved, err := ftpResolve(root, root)
	if err != nil {
		t.Fatalf("ftpResolve(root): %v", err)
	}
	if resolved == "" {
		t.Fatal("ftpResolve(root) returned an empty path")
	}
	// A not-yet-existing child is allowed: STOU/STOR/MKD targets do not exist.
	if _, err := ftpResolve(root, filepath.Join(root, "new", "nested.txt")); err != nil {
		t.Fatalf("ftpResolve(new child): %v", err)
	}
}
