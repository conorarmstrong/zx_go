package main

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeZip builds a zip of name -> content in a temp dir and returns its path.
// Names are stored in the order given.
func writeZip(t *testing.T, entries [][2]string) string {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, e := range entries {
		w, err := zw.Create(e[0])
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(e[1])); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "game.zip")
	if err := os.WriteFile(p, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestExtractLoadableFindsTheTape(t *testing.T) {
	zp := writeZip(t, [][2]string{{"readme.txt", "hello"}, {"GAME/Game.TAP", "tapebytes"}})
	dest := t.TempDir()
	got, err := extractLoadable(zp, dest)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(got) != dest || filepath.Base(got) != "Game.TAP" {
		t.Fatalf("extracted to %q, want %q", got, filepath.Join(dest, "Game.TAP"))
	}
	data, err := os.ReadFile(got)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "tapebytes" {
		t.Fatalf("content %q, want %q", data, "tapebytes")
	}
}

// Several loadable files: the first by name, so side A comes before side B
// and disk 1 before disk 2, whatever order the archive stores them in.
func TestExtractLoadablePicksFirstByName(t *testing.T) {
	zp := writeZip(t, [][2]string{{"Game - Side B.tzx", "b"}, {"game - side A.tzx", "a"}})
	got, err := extractLoadable(zp, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(got) != "game - side A.tzx" {
		t.Fatalf("picked %q, want side A", filepath.Base(got))
	}
}

func TestExtractLoadableNothingLoadable(t *testing.T) {
	zp := writeZip(t, [][2]string{{"readme.txt", "hello"}, {"cover.jpg", "x"}})
	_, err := extractLoadable(zp, t.TempDir())
	if err == nil || !strings.Contains(err.Error(), ".tap") {
		t.Fatalf("want an error naming the supported types, got %v", err)
	}
}

// A path in the archive cannot place the file outside the destination.
func TestExtractLoadableStaysInDest(t *testing.T) {
	zp := writeZip(t, [][2]string{{"../../escape.sna", "s"}})
	dest := t.TempDir()
	got, err := extractLoadable(zp, dest)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(got) != dest {
		t.Fatalf("extracted outside the destination: %q", got)
	}
}

// An entry larger than any Spectrum file is refused rather than written out.
func TestExtractLoadableRefusesOversizedEntry(t *testing.T) {
	big := strings.Repeat("\x00", maxArchiveEntry+1)
	zp := writeZip(t, [][2]string{{"huge.tap", big}})
	if _, err := extractLoadable(zp, t.TempDir()); err == nil {
		t.Fatal("an oversized entry was extracted")
	}
}

func TestExtractLoadableNotAZip(t *testing.T) {
	p := filepath.Join(t.TempDir(), "broken.zip")
	if err := os.WriteFile(p, []byte("not a zip"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := extractLoadable(p, t.TempDir()); err == nil {
		t.Fatal("a corrupt archive was accepted")
	}
}

// Two archives with the same file name, in different folders, must not share
// an extract folder: the second would overwrite what the first extracted.
func TestArchiveExtractDirIsPerOpen(t *testing.T) {
	a, err := archiveExtractDir(filepath.Join(t.TempDir(), "game.zip"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.RemoveAll(a) }()
	b, err := archiveExtractDir(filepath.Join(t.TempDir(), "game.zip"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.RemoveAll(b) }()
	if a == b {
		t.Fatalf("both archives extract to %s", a)
	}
}
