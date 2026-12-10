package touch

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStageFileKeepsBytesAndLowercaseExtension(t *testing.T) {
	dir := t.TempDir()
	path, err := StageFile(dir, "Manic Miner.TZX", strings.NewReader("ZXTape!\x1a\x01\x14"))
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(path) != dir {
		t.Errorf("staged outside %s: %s", dir, path)
	}
	if filepath.Ext(path) != ".tzx" {
		t.Errorf("extension %q, want .tzx", filepath.Ext(path))
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "ZXTape!\x1a\x01\x14" {
		t.Errorf("staged bytes %q", got)
	}
}

// A picker name can carry provider path segments (Android document IDs look
// like "primary:Download/game.sna"); only the extension is used, so nothing
// can be written outside the staging directory.
func TestStageFileIgnoresPathInName(t *testing.T) {
	dir := t.TempDir()
	path, err := StageFile(dir, "../../primary:Download/game.sna", strings.NewReader("x"))
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(path) != dir || filepath.Ext(path) != ".sna" {
		t.Errorf("staged as %s", path)
	}
}

func TestStageFileRejectsNameWithoutExtension(t *testing.T) {
	if _, err := StageFile(t.TempDir(), "msf:1234", strings.NewReader("x")); err == nil {
		t.Fatal("expected an error for a name with no extension")
	}
}

// Loading a second file replaces the first rather than piling up copies.
func TestStageFileReplacesPreviousStage(t *testing.T) {
	dir := t.TempDir()
	if _, err := StageFile(dir, "a.tap", strings.NewReader("first")); err != nil {
		t.Fatal(err)
	}
	path, err := StageFile(dir, "b.tap", strings.NewReader("second"))
	if err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(path)
	if string(got) != "second" {
		t.Errorf("got %q", got)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Errorf("%d files in staging dir, want 1", len(entries))
	}
}
