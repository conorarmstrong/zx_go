package ay

import "testing"

// BenchmarkMixIntoStereo is the audio callback's AY cost: one 50 Hz frame of
// 44.1 kHz stereo (882 frames) with all three channels, noise and envelope on.
func BenchmarkMixIntoStereo(b *testing.B) {
	a := New()
	for _, w := range [][2]byte{{0, 0x40}, {2, 0x55}, {4, 0x70}, {6, 0x08}, {7, 0x00}, {8, 0x1F}, {9, 0x1F}, {10, 0x1F}, {11, 0x40}, {13, 0x0E}} {
		a.WriteRegister(w[0], w[1])
	}
	buf := make([]int16, 882*2)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		a.MixIntoStereo(buf)
	}
}
