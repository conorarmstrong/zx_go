package plus3fdc

import (
	"os"
	"path/filepath"
	"testing"
)

// A save replaces the file by rename, never by truncating it in place, so a
// failure part way cannot destroy the previous copy. A hard link to the old
// file therefore still reads the old bytes.
func TestSaveDiskDoesNotTruncateInPlace(t *testing.T) {
	dir := t.TempDir()
	path, link := filepath.Join(dir, "image"), filepath.Join(dir, "link")
	if err := os.WriteFile(path, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(path, link); err != nil {
		t.Skipf("no hard links here: %v", err)
	}
	fdc := New()
	fdc.fdc.AttachDisk(0, dsDisk(t))

	if err := fdc.SaveDisk(0, path); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(link); err != nil || string(got) != "old" {
		t.Errorf("previous file was overwritten in place (err %v)", err)
	}
}

func TestSaveDSKDoesNotTruncateInPlace(t *testing.T) {
	dir := t.TempDir()
	path, link := filepath.Join(dir, "image"), filepath.Join(dir, "link")
	if err := os.WriteFile(path, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(path, link); err != nil {
		t.Skipf("no hard links here: %v", err)
	}
	if err := dsDisk(t).SaveDSK(path); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(link); err != nil || string(got) != "old" {
		t.Errorf("previous file was overwritten in place (err %v)", err)
	}
}
