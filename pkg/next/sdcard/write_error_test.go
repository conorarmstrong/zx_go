package sdcard

import (
	"errors"
	"testing"
)

type failingWrites struct{ BlockSource }

func (failingWrites) ReadBlock(uint32, []byte) error  { return nil }
func (failingWrites) WriteBlock(uint32, []byte) error { return errors.New("write failed") }
func (failingWrites) Capacity() uint32                { return 1024 }

// A block the image refuses is answered with the write-error data response
// $0D, not data accepted.
func TestWriteErrorDataResponse(t *testing.T) {
	for name, tc := range map[string]struct{ cmd, token byte }{
		"CMD24": {24, 0xFE},
		"CMD25": {25, 0xFC},
	} {
		t.Run(name, func(t *testing.T) {
			c := NewCard(failingWrites{})
			start, write := c.handleWriteBlockStart, c.handleWriteByte
			if tc.cmd == 25 {
				start, write = c.handleWriteMultiBlockStart, c.handleMultiWriteByte
			}
			start(0)
			c.rxQueue = c.rxQueue[:0]
			write(tc.token)
			for range 512 + 2 {
				write(0)
			}
			if len(c.rxQueue) == 0 || c.rxQueue[0] != 0x0D {
				t.Errorf("data response = % X, want 0D", c.rxQueue)
			}
		})
	}
}
