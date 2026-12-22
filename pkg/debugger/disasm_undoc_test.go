package debugger

import "testing"

func TestDisasmUndocumentedIndexHalves(t *testing.T) {
	cases := []struct {
		bytes         []byte
		mnem, operand string
		n             int
	}{
		{[]byte{0xDD, 0x24}, "INC", "IXH", 2},
		{[]byte{0xDD, 0x25}, "DEC", "IXH", 2},
		{[]byte{0xDD, 0x26, 0x12}, "LD", "IXH,$12", 3},
		{[]byte{0xDD, 0x2C}, "INC", "IXL", 2},
		{[]byte{0xDD, 0x2D}, "DEC", "IXL", 2},
		{[]byte{0xFD, 0x2E, 0x34}, "LD", "IYL,$34", 3},
		{[]byte{0xDD, 0x44}, "LD", "B,IXH", 2},
		{[]byte{0xDD, 0x5D}, "LD", "E,IXL", 2},
		{[]byte{0xDD, 0x67}, "LD", "IXH,A", 2},
		{[]byte{0xDD, 0x65}, "LD", "IXH,IXL", 2},
		{[]byte{0xFD, 0x7C}, "LD", "A,IYH", 2},
		{[]byte{0xDD, 0x84}, "ADD A,", "IXH", 2},
		{[]byte{0xFD, 0xBD}, "CP ", "IYL", 2},
		// (IX+d) forms keep the real H and L.
		{[]byte{0xDD, 0x66, 0x01}, "LD", "H,(IX+1)", 3},
		{[]byte{0xDD, 0x75, 0x01}, "LD", "(IX+1),L", 3},
		// Unaffected opcodes and further prefixes: the prefix alone.
		{[]byte{0xDD, 0x04}, "DB $DD", "", 1},
		{[]byte{0xDD, 0x76}, "DB $DD", "", 1},
		{[]byte{0xDD, 0xEB}, "DB $DD", "", 1},
		{[]byte{0xDD, 0xDD, 0x21}, "DB $DD", "", 1},
		{[]byte{0xDD, 0xFD, 0x21}, "DB $DD", "", 1},
		{[]byte{0xFD, 0xED, 0x44}, "DB $FD", "", 1},
	}
	for _, c := range cases {
		got := Disassemble(makeReader(c.bytes), 0, 1)[0]
		if got.Mnem != c.mnem || got.Operand != c.operand || len(got.Bytes) != c.n {
			t.Errorf("% X: got {%q %q %d}, want {%q %q %d}", c.bytes,
				got.Mnem, got.Operand, len(got.Bytes), c.mnem, c.operand, c.n)
		}
	}
}
