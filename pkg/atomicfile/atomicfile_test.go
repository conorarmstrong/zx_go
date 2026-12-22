package atomicfile

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestWriteReplacesTheFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "out.bin")
	if err := os.WriteFile(path, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	err := Write(path, 0o644, func(w io.Writer) error {
		_, err := w.Write([]byte("new"))
		return err
	})
	if err != nil {
		t.Fatalf("Write: %v", err)
	}
	if got, _ := os.ReadFile(path); string(got) != "new" {
		t.Errorf("file = %q, want %q", got, "new")
	}
}

// A failure part way through must leave the previous file exactly as it was,
// and no temporary file behind.
func TestFailedWriteLeavesTheOldFileAlone(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "out.bin")
	if err := os.WriteFile(path, []byte("precious"), 0o644); err != nil {
		t.Fatal(err)
	}
	boom := errors.New("boom")
	err := Write(path, 0o644, func(w io.Writer) error {
		_, _ = w.Write([]byte("half"))
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v, want %v", err, boom)
	}
	if got, _ := os.ReadFile(path); string(got) != "precious" {
		t.Errorf("file = %q, want the original", got)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Errorf("directory holds %d entries after a failed write, want 1", len(entries))
	}
}

// Replacing the file must not replace what the user set up around it: a link
// into another folder, or permissions tighter than the default.
func TestWriteKeepsLinksAndPermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks and Unix permissions")
	}
	dir := t.TempDir()
	real, link := filepath.Join(dir, "real.dsk"), filepath.Join(dir, "link.dsk")
	if err := os.WriteFile(real, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	if err := Write(link, 0o644, func(w io.Writer) error { _, err := w.Write([]byte("new")); return err }); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(real); string(got) != "new" {
		t.Errorf("the link's target holds %q, want new", got)
	}
	if fi, err := os.Lstat(link); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Error("the link was replaced by a file")
	}
	if fi, err := os.Stat(real); err != nil || fi.Mode().Perm() != 0o600 {
		t.Errorf("permissions became %v, want 0600", fi.Mode().Perm())
	}
}

// A rename does not care that the file it replaces is read-only, but the user
// who made it so does.
func TestWriteRefusesAReadOnlyFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "master.dsk")
	if err := os.WriteFile(path, []byte("master"), 0o444); err != nil {
		t.Fatal(err)
	}
	if os.Geteuid() == 0 {
		t.Skip("root can write to anything")
	}
	if err := Write(path, 0o644, func(w io.Writer) error { return nil }); err == nil {
		t.Error("a read-only file was overwritten")
	}
	if got, _ := os.ReadFile(path); string(got) != "master" {
		t.Errorf("file = %q, want the original", got)
	}
}
