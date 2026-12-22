package main

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/conorarmstrong/zx_go/pkg/roms"
	"github.com/conorarmstrong/zx_go/pkg/trace"
)

func TestDebuggerCommandsRefuseAMachineWithNoULA(t *testing.T) {
	for _, model := range []roms.SpectrumModel{roms.ModelZX81, roms.ModelZX80, roms.ModelSAM} {
		for _, cmd := range []string{"watch-port $FE", "xref 0010", "trace-divmmc-ram"} {
			emu, err := newEmulator(model)
			if err != nil {
				t.Fatalf("newEmulator: %v", err)
			}
			d := &remoteDebugger{emu: emu}
			d.paused.Store(true)
			if got := d.handleCommand(cmd); !strings.HasPrefix(got, "ERR") || !strings.Contains(got, "no ULA") {
				t.Errorf("%s: %s = %q", roms.GetModelName(model), cmd, got)
			}
		}
	}
}

func TestTracePathsOmitTheULAWhereThereIsNone(t *testing.T) {
	emu, err := newEmulator(roms.ModelZX81)
	if err != nil {
		t.Fatalf("newEmulator: %v", err)
	}
	f := &cliFlags{traceOutput: filepath.Join(t.TempDir(), "trace.jsonl")}
	f.traceChannels, err = trace.ParseChannels("ports")
	if err != nil {
		t.Fatal(err)
	}
	_, closeFn := installTraceHooks(emu, f)
	defer closeFn()
	dumpState(emu)
	sc := &snapshotConfig{emu: emu, saveScreens: true, prefix: filepath.Join(t.TempDir(), "s")}
	sc.emit()
}

func TestHeadlessZX81RecordingFlags(t *testing.T) {
	dir := t.TempDir()
	for _, flag := range []string{
		"--trace-db=" + filepath.Join(dir, "t.db"),
		"--read-tape=" + filepath.Join(dir, "r.txt"),
		"--snapshot-every=1",
		"--dump-state=2",
	} {
		if code, out := runMain(t, "--headless", "--zx81", "--frames=2", flag); code != 0 {
			t.Errorf("%s: exit status %d\n%.2000s", flag, code, out)
		}
	}
}

func TestSAMHeadlessRefusesFlagsItCannotHonour(t *testing.T) {
	code, out := runMain(t, "--sam", "--headless", "--frames=1", "--debugger-port=1", "--tape=x.tap", "--trd=x.trd", "--dump-state=1")
	if code != 2 {
		t.Errorf("exit status %d, want 2\n%s", code, out)
	}
	for _, name := range []string{"--debugger-port", "--tape", "--trd", "--dump-state"} {
		if !strings.Contains(out, name) {
			t.Errorf("message does not name %s:\n%s", name, out)
		}
	}
	png := filepath.Join(t.TempDir(), "s.png")
	if code, out := runMain(t, "--sam", "--headless", "--frames=1", "--no-sound", "--log-level=warn", "--save-screen="+png); code != 0 {
		t.Errorf("honoured flags: exit status %d\n%s", code, out)
	}
}
