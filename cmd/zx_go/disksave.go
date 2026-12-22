package main

import (
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/storage"

	"github.com/conorarmstrong/zx_go/pkg/atomicfile"
	"github.com/conorarmstrong/zx_go/pkg/betadisk"
	"github.com/conorarmstrong/zx_go/pkg/sam"
)

// Saving and ejecting TR-DOS, DISCiPLE and SAM Coupé disks. Guest writes stay
// in the mounted image until they are saved, as on every other drive here, so
// running a game disk can never damage its file.

// mediaKind is a family of two-drive disk interfaces.
type mediaKind int

const (
	mediaTRDOS mediaKind = iota
	mediaDisciple
	mediaSAM
)

// mediaName names one drive's disk, as the menus and prompts do.
func mediaName(kind mediaKind, drive int) string {
	switch kind {
	case mediaTRDOS:
		return "TR-DOS disk " + string(rune('A'+drive))
	case mediaDisciple:
		return fmt.Sprintf("DISCiPLE disk %d", drive+1)
	default:
		return fmt.Sprintf("SAM disk %d", drive+1)
	}
}

func (e *emulator) trdosDisk(drive int) *betadisk.Image {
	if e.betaDisk == nil {
		return nil
	}
	return e.betaDisk.FDC.Disk(drive)
}

func (e *emulator) samDisk(drive int) *sam.Disk {
	if e.sam == nil {
		return nil
	}
	return e.sam.FDC[drive].Disk()
}

// mediaInserted reports whether the drive holds a disk.
func (e *emulator) mediaInserted(kind mediaKind, drive int) bool {
	e.coreMu.Lock()
	defer e.coreMu.Unlock()
	switch kind {
	case mediaTRDOS:
		return e.trdosDisk(drive) != nil
	case mediaDisciple:
		dev := e.peripherals.GetDisciple()
		return dev != nil && dev.HasDisk(drive)
	default:
		return e.samDisk(drive) != nil
	}
}

// unsavedDisks names the drives of one kind holding unsaved guest writes. The
// caller holds coreMu.
func (e *emulator) unsavedDisks(kind mediaKind) []string {
	var out []string
	for drive := 0; drive < 2; drive++ {
		var modified bool
		switch kind {
		case mediaTRDOS:
			img := e.trdosDisk(drive)
			modified = img != nil && img.Modified()
		case mediaDisciple:
			dev := e.peripherals.GetDisciple()
			modified = dev != nil && dev.DiskModified(drive)
		case mediaSAM:
			disk := e.samDisk(drive)
			modified = disk != nil && disk.Modified()
		}
		if modified {
			out = append(out, mediaName(kind, drive))
		}
	}
	return out
}

// unsavedDisk is unsavedDisks for a single drive, for confirmDiscard.
func (e *emulator) unsavedDisk(kind mediaKind, drive int) []string {
	e.coreMu.Lock()
	defer e.coreMu.Unlock()
	return modifiedOnly(slices.Contains(e.unsavedDisks(kind), mediaName(kind, drive)), mediaName(kind, drive))
}

// mediaExts lists the file types the drive's disk can be saved as, best first.
func (e *emulator) mediaExts(kind mediaKind, drive int) []string {
	e.coreMu.Lock()
	defer e.coreMu.Unlock()
	switch kind {
	case mediaTRDOS:
		return []string{".trd"}
	case mediaDisciple:
		if dev := e.peripherals.GetDisciple(); dev != nil && dev.FitsMGT(drive) {
			return []string{".mgt", ".dsk"}
		}
		return []string{".dsk"}
	default:
		if disk := e.samDisk(drive); disk != nil && disk.FitsMGT() {
			return []string{".mgt", ".sad"}
		}
		return []string{".sad"}
	}
}

// saveMedia writes the drive's disk to path, in the format its extension names.
// The core is held throughout, so no guest write lands between the copy and
// the disk being marked saved.
func (e *emulator) saveMedia(kind mediaKind, drive int, path string) error {
	e.coreMu.Lock()
	defer e.coreMu.Unlock()
	empty := fmt.Errorf("there is no %s to save", mediaName(kind, drive))
	write := func(data []byte) error {
		return atomicfile.Write(path, 0o644, func(w io.Writer) error {
			_, err := w.Write(data)
			return err
		})
	}
	switch kind {
	case mediaTRDOS:
		img := e.trdosDisk(drive)
		if img == nil {
			return empty
		}
		if err := write(img.Bytes()); err != nil {
			return err
		}
		img.MarkSaved()
	case mediaDisciple:
		dev := e.peripherals.GetDisciple()
		if dev == nil || !dev.HasDisk(drive) {
			return empty
		}
		return dev.SaveDisk(drive, path)
	case mediaSAM:
		disk := e.samDisk(drive)
		if disk == nil {
			return empty
		}
		data, err := disk.Serialize(filepath.Ext(path))
		if err != nil {
			return err
		}
		if err := write(data); err != nil {
			return err
		}
		disk.MarkSaved()
	}
	return nil
}

// ejectMedia removes the drive's disk.
func (e *emulator) ejectMedia(kind mediaKind, drive int) {
	e.coreMu.Lock()
	defer e.coreMu.Unlock()
	switch kind {
	case mediaTRDOS:
		if e.betaDisk != nil {
			e.betaDisk.FDC.Mount(drive, nil)
		}
	case mediaDisciple:
		if dev := e.peripherals.GetDisciple(); dev != nil {
			dev.EjectDisk(drive)
		}
	case mediaSAM:
		if e.sam != nil {
			e.sam.FDC[drive].Eject()
		}
	}
}

// saveMediaAs shows a save picker and writes the drive's disk to the choice.
func saveMediaAs(emu *emulator, w fyne.Window, kind mediaKind, drive int) {
	name := mediaName(kind, drive)
	if !emu.mediaInserted(kind, drive) {
		dialog.ShowInformation("Save Disk", "There is no "+name+" to save.", w)
		return
	}
	exts := emu.mediaExts(kind, drive)
	fd := dialog.NewFileSave(func(writer fyne.URIWriteCloser, err error) {
		if err != nil {
			dialog.ShowError(err, w)
			return
		}
		if writer == nil {
			return
		}
		path := writer.URI().Path()
		_ = writer.Close()
		if path, err = saveTarget(path, exts...); err != nil {
			dialog.ShowError(err, w)
			return
		}
		if err := emu.saveMedia(kind, drive, path); err != nil {
			dialog.ShowError(fmt.Errorf("save %s: %w", name, err), w)
			return
		}
		dialog.ShowInformation("Disk Saved", name+" saved to:\n"+filepath.Base(path), w)
	}, w)
	fd.SetFilter(storage.NewExtensionFileFilter(exts))
	showFileDialog(fd, w)
}

// saveMediaItem and ejectMediaItem are one drive's File menu items.
func saveMediaItem(emu *emulator, w fyne.Window, kind mediaKind, drive int) *fyne.MenuItem {
	return fyne.NewMenuItem("Save "+menuCase(mediaName(kind, drive))+" As...", func() {
		saveMediaAs(emu, w, kind, drive)
	})
}

func ejectMediaItem(emu *emulator, w fyne.Window, kind mediaKind, drive int) *fyne.MenuItem {
	return fyne.NewMenuItem("Eject "+menuCase(mediaName(kind, drive)), func() {
		confirmDiscard(w, "Eject Disk", emu.unsavedDisk(kind, drive), func() { emu.ejectMedia(kind, drive) })
	})
}

func menuCase(name string) string { return strings.Replace(name, " disk ", " Disk ", 1) }
