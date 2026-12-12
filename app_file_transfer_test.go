package main

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/ys-ll/uniterm/backend/session"
)

// Regression (security.md medium): the temp copy of a remote file was
// created 0644 — readable by other local users while it is being edited.
func TestWriteExtEditTempUsesPrivateFileMode(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("permission bits are not enforced on Windows")
	}
	dir := t.TempDir()

	tmp, err := writeExtEditTemp(dir, "remote", []byte{0xde, 0xad, 0xbe, 0xef}, ".txt", []byte("content"))
	if err != nil {
		t.Fatalf("writeExtEditTemp: %v", err)
	}
	if perm := modePerm(t, tmp); perm != 0o600 {
		t.Fatalf("temp file mode = %04o, want 0600", perm)
	}
}

func modePerm(t *testing.T, path string) os.FileMode {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat %s: %v", path, err)
	}
	return info.Mode().Perm()
}

// Regression (2026-12-12 audit): a local-file session makes the file backend's
// "remote" side the operator's own disk, so the remote-path bindings must obey
// the same grant model as the *Local siblings (X-da7acba88d).
func TestRemoteFileBindingsGateLocalBackedSessions(t *testing.T) {
	dir := t.TempDir()
	victim := filepath.Join(dir, "id_ed25519")
	if err := os.WriteFile(victim, []byte("PRIVATE KEY"), 0o600); err != nil {
		t.Fatalf("write victim: %v", err)
	}
	a := &App{sessionManager: session.NewSessionManager()}
	sess := session.NewLocalFileSession("local-file-1")
	a.sessionManager.Add(sess)

	// Ungranted: every remote-path binding must refuse before touching disk.
	if _, err := a.SftpGetContent("local-file-1", victim); err == nil {
		t.Fatal("SftpGetContent on a local-file session read an ungranted path")
	}
	if err := a.SftpPutContent("local-file-1", victim, "eA==", "utf-8"); err == nil {
		t.Fatal("SftpPutContent on a local-file session wrote an ungranted path")
	}
	if err := a.SftpRemove("local-file-1", dir, true); err == nil {
		t.Fatal("SftpRemove on a local-file session removed an ungranted tree")
	}
	if _, err := a.SftpGet("local-file-1", victim, filepath.Join(dir, "out"), false); err == nil {
		t.Fatal("SftpGet on a local-file session read an ungranted remote path")
	}
	if _, err := a.SftpPut("local-file-1", victim, "/tmp/x", false); err == nil {
		t.Fatal("SftpPut on a local-file session read an ungranted local path")
	}

	// Granted directory: the same calls go through.
	fileGrants.addDir(dir)
	t.Cleanup(func() { fileGrants.mu.Lock(); delete(fileGrants.dirs, filepath.Clean(dir)); fileGrants.mu.Unlock() })
	got, err := a.SftpGetContent("local-file-1", victim)
	if err != nil {
		t.Fatalf("SftpGetContent on a granted path: %v", err)
	}
	if got != base64.StdEncoding.EncodeToString([]byte("PRIVATE KEY")) {
		t.Fatalf("SftpGetContent returned %q", got)
	}
}

// Regression (2026-12-12 audit): SftpRetryTransfer re-runs a renderer-supplied
// transfer spec, so it needs the same traversal + grant check as the original
// transfer (X-4aac9dd624).
func TestSftpRetryTransferRejectsUngrantedLocalPath(t *testing.T) {
	dir := t.TempDir()
	fileGrants.addDir(dir)
	t.Cleanup(func() { fileGrants.mu.Lock(); delete(fileGrants.dirs, filepath.Clean(dir)); fileGrants.mu.Unlock() })

	a := &App{sessionManager: session.NewSessionManager()}
	a.sessionManager.Add(session.NewLocalFileSession("local-file-2"))

	cases := []struct{ name, local string }{
		{"dot-dot", filepath.Join(dir, "..", "elsewhere", "x")},
		{"ungranted", filepath.Join(t.TempDir(), "x")},
	}
	for _, c := range cases {
		if _, err := a.SftpRetryTransfer("local-file-2", session.TransferSpec{
			Type: "upload", LocalPath: c.local, RemotePath: "/tmp/x",
		}, nil); err == nil {
			t.Fatalf("%s: retry accepted local path %q", c.name, c.local)
		}
	}
}

// Regression (2026-12-12 audit): the DB export/import-preview and container
// image-load bindings are the raw-path bindings that skipped the grant check
// (X-39e51c9820).
func TestRawDBCSVBindingsRequireGrant(t *testing.T) {
	if serverMode {
		t.Skip("server build relies on tenant confinement instead")
	}
	dir := t.TempDir()
	csv := filepath.Join(dir, "data.csv")
	if err := os.WriteFile(csv, []byte("a,b\n1,2\n"), 0o600); err != nil {
		t.Fatalf("write csv: %v", err)
	}
	if _, err := (&App{}).DBPreviewCSV(csv); err == nil {
		t.Fatal("DBPreviewCSV read an ungranted path")
	}
	dump := filepath.Join(dir, "dump.sql")
	if _, err := (&App{}).DumpTableToFile("sid", "db", "t", true, true, dump, 10); err == nil {
		t.Fatal("DumpTableToFile wrote an ungranted path")
	}
	if err := requireDesktopFileGrant(csv); err == nil {
		t.Fatal("requireDesktopFileGrant accepted an ungranted path")
	}
	fileGrants.addFile(csv)
	t.Cleanup(func() { fileGrants.mu.Lock(); delete(fileGrants.files, filepath.Clean(csv)); fileGrants.mu.Unlock() })
	if err := requireDesktopFileGrant(csv); err != nil {
		t.Fatalf("requireDesktopFileGrant rejected a granted path: %v", err)
	}
}
