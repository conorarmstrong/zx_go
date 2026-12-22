package install

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// The boot path is core 3.02.05's, the newest public core, whose loader is
// bundled. ZX_GO_NEXT_CORE=3.02.03 selects the older core's wide boot ROM
// window and its loader, which is not bundled and so must be installed.
func TestBootCore(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("ZX_GO_NEXT_ROM_DIR", dir)
	for _, core := range []string{"", "3.02.05"} {
		t.Setenv("ZX_GO_NEXT_CORE", core)
		if l, low := BootCore(); l != FPGABootROM || !low {
			t.Errorf("core %q: %q low=%v, want %q narrow", core, l, low, FPGABootROM)
		}
	}

	// A loader installed for the older core does not displace the default.
	if err := os.WriteFile(filepath.Join(dir, FPGABootROM30203), make([]byte, 8192), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ZX_GO_NEXT_CORE", "")
	if l, low := BootCore(); l != FPGABootROM || !low {
		t.Errorf("3.02.03 loader installed: %q low=%v, want %q narrow", l, low, FPGABootROM)
	}

	t.Setenv("ZX_GO_NEXT_CORE", "3.02.03")
	l, low := BootCore()
	if l != FPGABootROM30203 || low {
		t.Errorf("forced 3.02.03: %q low=%v, want %q wide", l, low, FPGABootROM30203)
	}
	if err := os.Remove(filepath.Join(dir, FPGABootROM30203)); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadROM(l); !errors.Is(err, ErrROMNotInstalled) {
		t.Errorf("3.02.03 loader not installed: err = %v, want ErrROMNotInstalled", err)
	}
}
