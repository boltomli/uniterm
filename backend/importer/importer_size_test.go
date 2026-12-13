package importer

import (
	"archive/zip"
	"bytes"
	"fmt"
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

// Regression (2026-12-12 audit F-c39e4fe8c5): a zip bomb / entry flood must be
// refused before anything is decompressed.
func TestParseXshellRejectsEntryFlood(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for i := 0; i <= maxXshellZipEntries; i++ {
		w, err := zw.Create(fmt.Sprintf("Xshell/Sessions/s%d.xsh", i))
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte("[CONNECTION]\nHost=10.0.0.1\n"))
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := parseXshell(buf.Bytes()); err == nil {
		t.Fatal("an archive with an excessive entry count was parsed")
	}

	// An oversized entry is skipped (with a warning), not decompressed whole.
	buf.Reset()
	zw = zip.NewWriter(&buf)
	w, err := zw.Create("Xshell/Sessions/big.xsh")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write(bytes.Repeat([]byte("A"), maxXshellEntryBytes+1024))
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	res, err := parseXshell(buf.Bytes())
	if err != nil {
		t.Fatalf("parseXshell(oversized entry): %v", err)
	}
	for _, c := range res.Connections {
		if strings.Contains(c.Name, "big") {
			t.Fatalf("an oversized entry produced a connection: %+v", c)
		}
	}
}
