package rzx

import (
	"os"
	"path/filepath"
	"testing"
)

// A save replaces the file by rename, never by truncating it in place, so a
// failure part way cannot destroy the previous copy. A hard link to the old
// file therefore still reads the old bytes.
func TestWriteFileDoesNotTruncateInPlace(t *testing.T) {
	dir := t.TempDir()
	path, link := filepath.Join(dir, "image"), filepath.Join(dir, "link")
	if err := os.WriteFile(path, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(path, link); err != nil {
		t.Skipf("no hard links here: %v", err)
	}

	if err := NewRecording().WriteFile(path, WriteOptions{}); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(link); err != nil || string(got) != "old" {
		t.Errorf("previous file was overwritten in place (err %v)", err)
	}
}
