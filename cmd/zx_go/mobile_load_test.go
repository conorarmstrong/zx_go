package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/conorarmstrong/zx_go/pkg/roms"
	"github.com/conorarmstrong/zx_go/pkg/snapshot"
)

func silentMobileEmulator(t *testing.T, model roms.SpectrumModel) *emulator {
	t.Helper()
	prev := cliFlagsActive
	nf := cliFlags{}
	if prev != nil {
		nf = *prev
	}
	nf.noSound = true
	cliFlagsActive = &nf
	t.Cleanup(func() { cliFlagsActive = prev })
	emu, err := newEmulator(model)
	if err != nil {
		t.Fatalf("newEmulator(%s): %v", roms.GetModelName(model), err)
	}
	return emu
}

// writeSnapshotOf saves a snapshot of a freshly built machine to dir/name.
func writeSnapshotOf(t *testing.T, model roms.SpectrumModel, dir, name string, format snapshot.SnapshotFormat) string {
	t.Helper()
	emu := silentMobileEmulator(t, model)
	snap, err := createSnapshotFromEmulator(emu)
	if err != nil {
		t.Fatal(err)
	}
	data, err := snap.SaveBytes(format)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestMobileFileModel(t *testing.T) {
	dir := t.TempDir()
	snap48 := writeSnapshotOf(t, roms.Model48K, dir, "loaded.z80", snapshot.FormatZ80)
	snap128 := writeSnapshotOf(t, roms.Model128K, dir, "loaded128.z80", snapshot.FormatZ80)
	prog := filepath.Join(dir, "loaded.p")
	if err := os.WriteFile(prog, []byte{0}, 0o644); err != nil {
		t.Fatal(err)
	}
	prog80 := filepath.Join(dir, "loaded.o")
	if err := os.WriteFile(prog80, []byte{0}, 0o644); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		path    string
		current roms.SpectrumModel
		want    roms.SpectrumModel
	}{
		// A 48K snapshot runs on any Spectrum, but not on a ZX81.
		{snap48, roms.ModelPlus3, roms.ModelPlus3},
		{snap48, roms.ModelZX81, roms.Model48K},
		// A 128K snapshot needs 128K paging: 48K has none and the +2A/+3
		// page differently, as File -> Open does on the desktop.
		{snap128, roms.Model48K, roms.Model128K},
		{snap128, roms.ModelPlus3, roms.Model128K},
		{snap128, roms.ModelPentagon, roms.ModelPentagon},
		// ZX81 / ZX80 programs pick their machine.
		{prog, roms.Model48K, roms.ModelZX81},
		{prog80, roms.ModelZX81, roms.ModelZX80},
	}
	for _, c := range cases {
		f, err := readMobileFile(c.path)
		if err != nil {
			t.Fatalf("%s: %v", filepath.Base(c.path), err)
		}
		if got := f.model(c.current); got != c.want {
			t.Errorf("%s on %s: model %s, want %s", filepath.Base(c.path),
				roms.GetModelName(c.current), roms.GetModelName(got), roms.GetModelName(c.want))
		}
	}
}

func TestMobileFileTapeStartsPlaying(t *testing.T) {
	dir := t.TempDir()
	// One 19-byte header block: length 19, flag 0, 17 header bytes, checksum.
	tap := append([]byte{19, 0, 0}, make([]byte, 18)...)
	path := filepath.Join(dir, "loaded.tap")
	if err := os.WriteFile(path, tap, 0o644); err != nil {
		t.Fatal(err)
	}
	f, err := readMobileFile(path)
	if err != nil {
		t.Fatal(err)
	}
	emu := silentMobileEmulator(t, roms.Model48K)
	if err := f.apply(emu); err != nil {
		t.Fatal(err)
	}
	tp := emu.ula.GetTapePlayer()
	if tp == nil || !tp.IsPlaying() {
		t.Fatal("tape not inserted and playing")
	}
}

func TestMobileFileSnapshotApplies(t *testing.T) {
	dir := t.TempDir()
	path := writeSnapshotOf(t, roms.Model48K, dir, "loaded.sna", snapshot.FormatSNA)
	f, err := readMobileFile(path)
	if err != nil {
		t.Fatal(err)
	}
	emu := silentMobileEmulator(t, roms.Model48K)
	emu.cpu.PC = 0x1234
	if err := f.apply(emu); err != nil {
		t.Fatal(err)
	}
	if emu.cpu.PC == 0x1234 {
		t.Error("snapshot CPU state not applied")
	}
}

func TestMobileFileRejectsUnsupportedType(t *testing.T) {
	path := filepath.Join(t.TempDir(), "loaded.dsk")
	if err := os.WriteFile(path, []byte{0}, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := readMobileFile(path); err == nil {
		t.Fatal("expected an error for .dsk")
	}
}
