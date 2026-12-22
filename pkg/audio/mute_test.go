package audio

import (
	"os"
	"path/filepath"
	"testing"
)

// Mute is about the host's speakers. A WAV recording is of the machine.
func TestMuteSilencesTheOutputNotTheRecording(t *testing.T) {
	t.Cleanup(func() { SetMuted(false) })
	path := filepath.Join(t.TempDir(), "r.wav")
	as := fakeSystem()
	as.SetDAC(&fakeDACSource{contrib: 1000})
	if err := as.StartRecording(path); err != nil {
		t.Fatal(err)
	}
	read := func() (peak byte) {
		p := make([]byte, 64)
		if _, err := fakeReader(as, 16).Read(p); err != nil {
			t.Fatal(err)
		}
		for _, b := range p {
			peak |= b
		}
		return peak
	}
	SetMuted(true)
	if read() != 0 {
		t.Error("muted output is not silent")
	}
	SetMuted(false)
	if read() == 0 {
		t.Error("unmuting did not bring the sound back")
	}
	if err := as.StopRecording(); err != nil {
		t.Fatal(err)
	}
	wav, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(wav) != 44+128 {
		t.Fatalf("recording is %d bytes, want 172", len(wav))
	}
	for i := 44; i < 44+64; i += 2 {
		if wav[i] == 0 && wav[i+1] == 0 {
			t.Fatal("the recording was muted too")
		}
	}
}
