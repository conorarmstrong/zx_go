package next

import "testing"

// A core reset, hard or soft, puts NR$82-85 back to all-enabled when NR$85's
// reset-type bit is set (zxnext.vhd:5052-5058), which it is out of reset
// (:1230). A guest's port restrictions therefore do not survive a soft reset
// unless it first clears that bit (written from NR$85 bit 7, :5509).
func TestSoftResetRestoresInternalPortEnables(t *testing.T) {
	d, _, _ := bootromHarness(t)
	for _, reg := range []byte{0x82, 0x83, 0x84} {
		d.WriteReg(reg, 0x00)
	}
	d.WriteReg(0x85, 0x80) // reset type 1, no enables
	d.WriteReg(0x02, 0x01) // soft reset
	for reg, want := range map[byte]byte{0x82: 0xFF, 0x83: 0xFF, 0x84: 0xFF, 0x85: 0x8F} {
		if got := d.ReadReg(reg); got != want {
			t.Errorf("NR$%02X after a soft reset = %#02x, want %#02x", reg, got, want)
		}
	}
}

func TestSoftResetKeepsInternalPortEnablesWhenResetTypeIsClear(t *testing.T) {
	d, _, _ := bootromHarness(t)
	d.WriteReg(0x84, 0x12)
	d.WriteReg(0x85, 0x05) // reset type 0, enables $5
	d.WriteReg(0x02, 0x01) // soft reset
	if got := d.ReadReg(0x84); got != 0x12 {
		t.Errorf("NR$84 after a soft reset with reset type 0 = %#02x, want $12", got)
	}
	if got := d.ReadReg(0x85); got != 0x05 {
		t.Errorf("NR$85 after a soft reset with reset type 0 = %#02x, want $05", got)
	}
}
