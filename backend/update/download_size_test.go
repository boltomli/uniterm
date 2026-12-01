package update

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestDownloadToFileLimit_DeclaredContentLength covers S-07: a release host (or
// anything that hijacked the connection) must not be able to make us write an
// unbounded payload before the sha256 check fails. The declared length is
// rejected before a single byte is read.
func TestDownloadToFileLimit_DeclaredContentLength(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "4096")
		_, _ = w.Write([]byte("short body"))
	}))
	defer srv.Close()
	useTestUpdateBase(t, srv.URL)

	dest := filepath.Join(t.TempDir(), "asset.bin")
	err := downloadToFileLimit(srv.URL+"/asset.bin", dest, "asset.bin", 1024, nil)
	if err == nil {
		t.Fatal("a payload larger than the budget must be refused")
	}
	if !strings.Contains(err.Error(), "claims 4096 bytes") {
		t.Fatalf("error should name the declared size, got: %v", err)
	}
}

// TestDownloadToFileLimit_StreamedOverflow covers the case where the host lies
// by omitting or understating Content-Length: the body is still bounded.
func TestDownloadToFileLimit_StreamedOverflow(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// No Content-Length: chunked transfer, so the header check cannot help.
		chunk := make([]byte, 512)
		for i := 0; i < 20; i++ {
			if _, err := w.Write(chunk); err != nil {
				return
			}
			w.(http.Flusher).Flush()
		}
	}))
	defer srv.Close()
	useTestUpdateBase(t, srv.URL)

	dest := filepath.Join(t.TempDir(), "asset.bin")
	err := downloadToFileLimit(srv.URL+"/asset.bin", dest, "asset.bin", 1024, nil)
	if err == nil {
		t.Fatal("a streamed payload larger than the budget must be refused")
	}
	if !strings.Contains(err.Error(), "exceeds") {
		t.Fatalf("error should report the overflow, got: %v", err)
	}
	fi, statErr := os.Stat(dest)
	if statErr != nil {
		t.Fatalf("stat dest: %v", statErr)
	}
	if fi.Size() > 1024+64*1024 {
		t.Fatalf("wrote %d bytes past a 1024-byte budget", fi.Size())
	}
}

// TestDownloadToFileLimit_UnderBudgetStillWorks keeps the happy path honest:
// the budget must not truncate a payload that fits.
func TestDownloadToFileLimit_UnderBudgetStillWorks(t *testing.T) {
	payload := strings.Repeat("uniterm", 128) // 896 bytes
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(payload))
	}))
	defer srv.Close()
	useTestUpdateBase(t, srv.URL)

	dest := filepath.Join(t.TempDir(), "asset.bin")
	if err := downloadToFileLimit(srv.URL+"/asset.bin", dest, "asset.bin", 1024, nil); err != nil {
		t.Fatalf("under-budget payload was rejected: %v", err)
	}
	got, err := os.ReadFile(dest)
	if err != nil {
		t.Fatalf("read dest: %v", err)
	}
	if string(got) != payload {
		t.Fatalf("payload corrupted: got %d bytes", len(got))
	}
}
