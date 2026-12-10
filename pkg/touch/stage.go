package touch

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// StageFile copies a picked file into dir so the emulator's path-based loaders
// can open it. Mobile pickers hand out URIs (Android content://, iOS
// security-scoped URLs), not filesystem paths, and the loaders pick the format
// by extension, so the copy is named "loaded" plus the original extension in
// lower case. Each call replaces the previous copy.
func StageFile(dir, name string, r io.Reader) (string, error) {
	ext := strings.ToLower(filepath.Ext(filepath.Base(name)))
	if ext == "" || strings.ContainsAny(ext, `/\:`) {
		return "", fmt.Errorf("cannot tell the file type of %q: the name has no extension", name)
	}
	old, _ := filepath.Glob(filepath.Join(dir, "loaded.*"))
	for _, p := range old {
		_ = os.Remove(p)
	}
	path := filepath.Join(dir, "loaded"+ext)
	f, err := os.Create(path)
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(f, r); err != nil {
		_ = f.Close()
		return "", err
	}
	return path, f.Close()
}
