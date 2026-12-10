package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/conorarmstrong/zx_go/pkg/roms"
	"github.com/conorarmstrong/zx_go/pkg/snapshot"
	"github.com/conorarmstrong/zx_go/pkg/ula"
)

// mobileMain is the Android/iOS entry point. mobile.go sets it in those builds;
// it is nil on the desktop, where main runs as before.
var mobileMain func()

// mobileFile is a game file picked in the mobile front end (mobile.go), parsed
// before it touches the machine so the front end can first move to the model
// the file needs. It covers the formats a phone user loads: tapes, snapshots
// and ZX80/ZX81 programs. Kept out of the android/ios build tags so it is
// tested on the desktop.
type mobileFile struct {
	kind string // "tape", "snapshot", "zx81", "zx80"
	tape *ula.TapePlayer
	snap *snapshot.Snapshot
	prog []byte
}

// mobileFileTypes is the picker's list of loadable extensions.
var mobileFileTypes = []string{".tap", ".tzx", ".z80", ".sna", ".szx", ".p", ".81", ".o", ".80"}

func readMobileFile(path string) (*mobileFile, error) {
	switch ext := strings.ToLower(filepath.Ext(path)); ext {
	case ".tap", ".tzx":
		tp := ula.NewTapePlayer()
		load := tp.LoadTAP
		if ext == ".tzx" {
			load = tp.LoadTZX
		}
		if err := load(path); err != nil {
			return nil, err
		}
		return &mobileFile{kind: "tape", tape: tp}, nil
	case ".z80", ".sna", ".szx":
		snap := snapshot.New()
		if err := snap.Load(path); err != nil {
			return nil, err
		}
		return &mobileFile{kind: "snapshot", snap: snap}, nil
	case ".p", ".81", ".o", ".80":
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		kind := "zx81"
		if ext == ".o" || ext == ".80" {
			kind = "zx80"
		}
		return &mobileFile{kind: kind, prog: data}, nil
	default:
		return nil, fmt.Errorf("unsupported file type %q (supported: %s)", ext, strings.Join(mobileFileTypes, " "))
	}
}

// model returns the machine the file must run on, given the current one. It
// keeps the current machine whenever that can run the file, matching the
// desktop File -> Open rules: a 128K snapshot moves 48K and +2A/+3 to a stock
// 128K (no paging, or a different paging scheme), and Spectrum files move a
// ZX80/ZX81 to a 48K.
func (f *mobileFile) model(current roms.SpectrumModel) roms.SpectrumModel {
	switch f.kind {
	case "zx81":
		return roms.ModelZX81
	case "zx80":
		return roms.ModelZX80
	}
	if f.kind == "snapshot" && f.snap.Memory.Is128K {
		switch current {
		case roms.Model48K, roms.ModelPlus2A, roms.ModelPlus3, roms.ModelZX80, roms.ModelZX81:
			return roms.Model128K
		}
		return current
	}
	if isZX8x(current) {
		return roms.Model48K
	}
	return current
}

// apply loads the file into emu, which must already be the model f.model
// asked for.
func (f *mobileFile) apply(emu *emulator) error {
	switch f.kind {
	case "tape":
		emu.ula.SetTapePlayer(f.tape)
		f.tape.Play()
		return nil
	case "snapshot":
		return applySnapshotToEmulator(emu, f.snap)
	}
	wasPaused := emu.paused.Load()
	emu.paused.Store(true)
	emu.coreMu.Lock()
	if f.kind == "zx81" {
		emu.zx8x.InjectP(f.prog)
	} else {
		emu.zx8x.InjectO(f.prog)
	}
	emu.coreMu.Unlock()
	emu.paused.Store(wasPaused)
	return nil
}
