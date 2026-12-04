package importer

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A hostile or accidentally huge import file must be refused before the parser
// (or the NyaTerm decrypt path, which allocates a plaintext buffer the size of
// the ciphertext) allocates anything for it.
func TestParseRejectsOversizedImportFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "huge.nya")
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	// Sparse file: no real bytes are written, only the size matters.
	if err := f.Truncate(maxImportBytes + 1); err != nil {
		f.Close()
		t.Skipf("cannot create a sparse file on this filesystem: %v", err)
	}
	f.Close()

	if _, err := Parse(FormatNyaTerm, path, ParseOptions{Password: "x"}); err == nil {
		t.Fatal("an oversized import file must be refused")
	} else if !strings.Contains(err.Error(), "too large") {
		t.Fatalf("unexpected error: %v", err)
	}
}

// A normal-sized file still reads end to end (regression guard for the capped
// read replacing os.ReadFile).
func TestParseReadsNormalFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config")
	if err := os.WriteFile(path, []byte("Host example\n  HostName example.com\n"), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	data, err := readImportFile(path)
	if err != nil {
		t.Fatalf("readImportFile: %v", err)
	}
	if !strings.Contains(string(data), "Host example") {
		t.Fatalf("content = %q", data)
	}
}
