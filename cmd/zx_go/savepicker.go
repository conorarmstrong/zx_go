package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/storage/repository"
)

// fileRepository is everything the toolkit's own file:// handler does.
type fileRepository interface {
	repository.AppendableRepository
	repository.HierarchicalRepository
	repository.ListableRepository
	repository.CopyableRepository
	repository.MovableRepository
}

// lazyFiles is the toolkit's file:// handler, except that opening a file for
// writing leaves it alone until something is written. The save picker opens
// the chosen file before handing it over, which emptied it, so a save that
// then failed had already destroyed the old file.
type lazyFiles struct{ fileRepository }

func (r lazyFiles) Writer(u fyne.URI) (fyne.URIWriteCloser, error) {
	return &lazyWriter{uri: u, open: r.fileRepository.Writer}, nil
}

type lazyWriter struct {
	uri  fyne.URI
	open func(fyne.URI) (fyne.URIWriteCloser, error)
	w    fyne.URIWriteCloser
}

func (l *lazyWriter) URI() fyne.URI { return l.uri }

func (l *lazyWriter) Write(b []byte) (int, error) {
	if l.w == nil {
		w, err := l.open(l.uri)
		if err != nil {
			return 0, err
		}
		l.w = w
	}
	return l.w.Write(b)
}

func (l *lazyWriter) Close() error {
	if l.w == nil {
		return nil
	}
	return l.w.Close()
}

// protectSavePickers installs lazyFiles. Call it once the app exists, which is
// when the toolkit registers its own handler.
func protectSavePickers() {
	repo, err := repository.ForScheme("file")
	if err != nil {
		return
	}
	if files, ok := repo.(fileRepository); ok {
		repository.Register("file", lazyFiles{files})
	}
}

// saveTarget is the file to write for a name chosen in a save picker: the name
// itself if it has one of exts, else with the first of them added. The picker
// only asks about replacing the name as typed, so an existing file under the
// longer name is refused.
func saveTarget(path string, exts ...string) (string, error) {
	if slices.Contains(exts, strings.ToLower(filepath.Ext(path))) {
		return path, nil
	}
	full := path + exts[0]
	if _, err := os.Stat(full); err == nil {
		return "", fmt.Errorf("%s already exists: to replace it, type its full name", filepath.Base(full))
	}
	return full, nil
}
