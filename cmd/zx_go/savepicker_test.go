package main

import (
	"os"
	"path/filepath"
	"testing"

	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/test"
)

func TestSavePickerLeavesTheFileUntilItIsWritten(t *testing.T) {
	app := test.NewApp()
	t.Cleanup(app.Quit)
	protectSavePickers()
	path := filepath.Join(t.TempDir(), "old.trd")
	if err := os.WriteFile(path, []byte("precious"), 0o644); err != nil {
		t.Fatal(err)
	}
	read := func() string { b, _ := os.ReadFile(path); return string(b) }

	w, err := storage.Writer(storage.NewFileURI(path)) // what the picker does
	if err != nil {
		t.Fatal(err)
	}
	if got := filepath.FromSlash(w.URI().Path()); got != path {
		t.Errorf("URI = %q", got)
	}
	_ = w.Close()
	if read() != "precious" {
		t.Fatalf("choosing the file changed it to %q", read())
	}

	w, err = storage.Writer(storage.NewFileURI(path))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte("ne")); err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write([]byte("w"))
	_ = w.Close()
	if read() != "new" {
		t.Errorf("wrote %q, want %q", read(), "new")
	}
	// The picker browses through the same handler.
	if l, err := storage.ListerForURI(storage.NewFileURI(filepath.Dir(path))); err != nil {
		t.Error(err)
	} else if items, err := l.List(); err != nil || len(items) != 1 {
		t.Errorf("List = %v, %v", items, err)
	}
}

func TestSaveTarget(t *testing.T) {
	dir := t.TempDir()
	at := func(n string) string { return filepath.Join(dir, n) }
	if err := os.WriteFile(at("taken.mgt"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ in, want string }{
		{"a.MGT", "a.MGT"}, {"a.dsk", "a.dsk"}, {"a", "a.mgt"}, {"game.img", "game.img.mgt"},
		{"taken.mgt", "taken.mgt"}, {"taken", ""},
	} {
		got, err := saveTarget(at(c.in), ".mgt", ".dsk")
		if c.want == "" {
			if err == nil {
				t.Errorf("%s: would replace a file nobody was asked about", c.in)
			}
			continue
		}
		if err != nil || got != at(c.want) {
			t.Errorf("%s: %q, %v; want %q", c.in, got, err, c.want)
		}
	}
}
