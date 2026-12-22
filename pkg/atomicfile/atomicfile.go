// Package atomicfile writes a file so that a failure part way through leaves
// any existing file at the path untouched.
package atomicfile

import (
	"io"
	"os"
	"path/filepath"
)

// Write streams fill's output into a temporary file beside path, flushes it to
// disk and renames it over path. If fill or any later step fails the temporary
// file is removed and path keeps its previous contents.
//
// An existing file is replaced the way writing into it would: a symbolic link
// is followed, its permissions are kept rather than set to perm, and one that
// is read-only is refused.
func Write(path string, perm os.FileMode, fill func(w io.Writer) error) (err error) {
	if real, lerr := filepath.EvalSymlinks(path); lerr == nil {
		path = real
		old, err := os.OpenFile(path, os.O_WRONLY, 0)
		if err != nil {
			return err
		}
		fi, err := old.Stat()
		_ = old.Close()
		if err != nil {
			return err
		}
		perm = fi.Mode().Perm()
	}
	f, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".tmp*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer func() {
		if err != nil {
			_ = f.Close()
			_ = os.Remove(tmp)
		}
	}()
	if err = fill(f); err != nil {
		return err
	}
	if err = f.Sync(); err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	if err = os.Chmod(tmp, perm); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
