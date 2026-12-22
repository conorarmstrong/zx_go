package install

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// A corrupt archive entry must leave the ROM already installed, not a
// truncated or damaged one.
func TestExtractFailureKeepsExistingFile(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.CreateHeader(&zip.FileHeader{Name: "rom", Method: zip.Store})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte("NEWROMDATA")); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	raw := bytes.Replace(buf.Bytes(), []byte("NEWROMDATA"), []byte("BADROMDATA"), 1)
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()
	dest := filepath.Join(dir, "rom")
	if err := os.WriteFile(dest, []byte("good"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := extractZipFile(zr.File[0], dest); err == nil {
		t.Fatal("corrupt entry extracted without error")
	}
	if got, err := os.ReadFile(dest); err != nil || string(got) != "good" {
		t.Errorf("existing file = %q (err %v), want it untouched", got, err)
	}
}
