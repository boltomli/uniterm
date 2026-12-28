package update

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

func TestExtractPortableZipRejectsTraversal(t *testing.T) {
	for _, name := range []string{
		"../uniterm.exe",
		"plugins/../../uniterm.exe",
		"/abs/uniterm.exe",
		`..\uniterm.exe`,
		`plugins\..\..\uniterm.exe`,
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			zipPath := filepath.Join(dir, "pkg.zip")
			f, err := os.Create(zipPath)
			if err != nil {
				t.Fatal(err)
			}
			zw := zip.NewWriter(f)
			w, err := zw.Create(name)
			if err != nil {
				t.Fatal(err)
			}
			_, _ = w.Write([]byte("MZ"))
			_ = zw.Close()
			_ = f.Close()

			stage := filepath.Join(dir, "stage")
			if err := os.Mkdir(stage, 0o755); err != nil {
				t.Fatal(err)
			}
			if _, err := extractPortableZip(stage, zipPath); err == nil {
				t.Fatalf("expected traversal entry %q to be rejected", name)
			}
		})
	}
}
