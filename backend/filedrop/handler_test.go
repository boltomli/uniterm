package filedrop

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

// dropBody builds the multipart body the renderer sends for one dropped file:
// path, size, file — in that order.
func dropBody(t *testing.T, rel string, content []byte, declaredSize int64) (*bytes.Buffer, string) {
	t.Helper()
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	if err := w.WriteField("path", rel); err != nil {
		t.Fatal(err)
	}
	if declaredSize >= 0 {
		if err := w.WriteField("size", strconv.FormatInt(declaredSize, 10)); err != nil {
			t.Fatal(err)
		}
	}
	fw, err := w.CreateFormFile("file", filepath.Base(rel))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fw.Write(content); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return &body, w.FormDataContentType()
}

func post(t *testing.T, root string, body *bytes.Buffer, contentType string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, URL, body)
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("X-UniTerm-File-Drop", "1")
	rec := httptest.NewRecorder()
	Handler(root, http.NotFoundHandler()).ServeHTTP(rec, req)
	return rec
}

func TestStageKeepsFileContent(t *testing.T) {
	root := t.TempDir()
	content := []byte("hello world")
	body, ct := dropBody(t, "a.txt", content, int64(len(content)))

	rec := post(t, root, body, ct)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var paths []string
	if err := json.Unmarshal(rec.Body.Bytes(), &paths); err != nil {
		t.Fatal(err)
	}
	if len(paths) != 1 {
		t.Fatalf("paths = %v", paths)
	}
	staged, err := os.ReadFile(paths[0])
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(staged, content) {
		t.Fatalf("staged %q, want %q", staged, content)
	}
}

// A webview that hands back an empty blob must fail loudly: staging it would
// upload a 0-byte file and the transfer panel would report success.
func TestStageRejectsShortContent(t *testing.T) {
	root := t.TempDir()
	body, ct := dropBody(t, "a.txt", nil, 4096)

	rec := post(t, root, body, ct)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 (body = %s)", rec.Code, rec.Body.String())
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("staging dir left behind: %v", entries)
	}
}

// Older renderers send no size field; they must keep working.
func TestStageWithoutDeclaredSize(t *testing.T) {
	root := t.TempDir()
	content := []byte("abc")
	body, ct := dropBody(t, "a.txt", content, -1)

	rec := post(t, root, body, ct)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
}

func TestStageDirectoryDrop(t *testing.T) {
	root := t.TempDir()
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	_ = w.WriteField("directory", "dir")
	_ = w.WriteField("path", "dir/a.txt")
	_ = w.WriteField("size", "2")
	fw, _ := w.CreateFormFile("file", "a.txt")
	_, _ = fw.Write([]byte("hi"))
	w.Close()

	rec := post(t, root, &body, w.FormDataContentType())
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var paths []string
	if err := json.Unmarshal(rec.Body.Bytes(), &paths); err != nil {
		t.Fatal(err)
	}
	if len(paths) != 1 || filepath.Base(paths[0]) != "dir" {
		t.Fatalf("paths = %v", paths)
	}
	if staged, err := os.ReadFile(filepath.Join(paths[0], "a.txt")); err != nil || string(staged) != "hi" {
		t.Fatalf("staged = %q, err = %v", staged, err)
	}
}
