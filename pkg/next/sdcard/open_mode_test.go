package sdcard

import (
	"os"
	"path/filepath"
	"testing"
)

// The F_OPEN create mode is the 2-bit field $0C: $00 open existing, $04 create
// new, $08 open or create, $0C create or truncate.
func TestOpenCreateModes(t *testing.T) {
	const write = 0x02
	for _, tc := range []struct {
		name     string
		mode     byte
		exists   bool
		wantErr  bool
		wantSize int64
	}{
		{"existing, present", 0x00, true, false, 3},
		{"existing, missing", 0x00, false, true, 0},
		{"new, present", 0x04, true, true, 0},
		{"new, missing", 0x04, false, false, 0},
		{"open or create, present", 0x08, true, false, 3},
		{"open or create, missing", 0x08, false, false, 0},
		{"truncate, present", 0x0C, true, false, 0},
		{"truncate, missing", 0x0C, false, false, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			path := filepath.Join(root, "f.bin")
			if tc.exists {
				if err := os.WriteFile(path, []byte("abc"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			m, err := NewHostDir(root)
			if err != nil {
				t.Fatal(err)
			}
			h, err := m.Open("/f.bin", write|tc.mode)
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tc.wantErr)
			}
			if err != nil {
				return
			}
			defer func() { _ = h.Close() }()
			st, err := h.Stat()
			if err != nil {
				t.Fatal(err)
			}
			if st.Size != tc.wantSize {
				t.Errorf("size = %d, want %d", st.Size, tc.wantSize)
			}
		})
	}
}
