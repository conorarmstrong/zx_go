package main

import (
	"context"
	"flag"
	"net"
	"os"
	"os/exec"
	"strconv"
	"testing"
	"time"

	"github.com/conorarmstrong/zx_go/pkg/roms"
)

// freePort returns a TCP port nothing is listening on.
func freePort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer func() { _ = ln.Close() }()
	return ln.Addr().(*net.TCPAddr).Port
}

func startDebugger(t *testing.T, emu *emulator) *remoteDebugger {
	t.Helper()
	d := newRemoteDebugger(emu, freePort(t), false, 0, false)
	if d == nil {
		t.Fatal("debugger did not start")
	}
	t.Cleanup(func() { _ = d.listener.Close() })
	return d
}

// The telnet debugger has no authentication, so it must not be reachable from
// the network.
func TestDebuggerListensOnLoopbackOnly(t *testing.T) {
	emu, err := newEmulator(roms.Model48K)
	if err != nil {
		t.Fatalf("newEmulator: %v", err)
	}
	d := startDebugger(t, emu)
	if ip := d.listener.Addr().(*net.TCPAddr).IP; !ip.IsLoopback() {
		t.Errorf("listening on %v, want loopback", ip)
	}
}

// A port that cannot be taken must leave the machine as it was: no pause that
// nothing can ever lift, no hooks.
func TestDebuggerListenFailureLeavesMachineUntouched(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer func() { _ = ln.Close() }()
	emu, err := newEmulator(roms.Model48K)
	if err != nil {
		t.Fatalf("newEmulator: %v", err)
	}
	d := newRemoteDebugger(emu, ln.Addr().(*net.TCPAddr).Port, true, 16, false)
	if d != nil {
		t.Fatal("debugger started on a busy port")
	}
	if emu.cpu.BreakpointCheck != nil {
		t.Error("BreakpointCheck installed by a debugger that did not start")
	}
	if emu.debugHistory != nil {
		t.Error("history ring installed by a debugger that did not start")
	}
}

// runMain runs main() with args in a child process and returns its exit status
// and output. The child is this test binary.
func runMain(t *testing.T, args ...string) (int, string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], append([]string{"-test.run=^TestMainProcess$", "--"}, args...)...)
	cmd.Env = append(os.Environ(), "ZXGO_TEST_MAIN=1", "HOME="+t.TempDir())
	out, err := cmd.CombinedOutput()
	if cmd.ProcessState == nil {
		t.Fatalf("child did not run: %v", err)
	}
	return cmd.ProcessState.ExitCode(), string(out)
}

func TestMainProcess(t *testing.T) {
	if os.Getenv("ZXGO_TEST_MAIN") != "1" {
		return
	}
	var args []string
	for i, a := range os.Args {
		if a == "--" {
			args = os.Args[i+1:]
			break
		}
	}
	os.Args = append([]string{"zx_go"}, args...)
	flag.CommandLine = flag.NewFlagSet("zx_go", flag.ExitOnError)
	main()
	os.Exit(0)
}

func TestHeadlessDebuggerThatCannotStartIsFatal(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer func() { _ = ln.Close() }()
	port := strconv.Itoa(ln.Addr().(*net.TCPAddr).Port)
	code, out := runMain(t, "--headless", "--frames=2", "--debugger-port="+port, "--debugger-pause-at-start")
	if code != 1 {
		t.Errorf("exit status %d, want 1\n%s", code, out)
	}
}

// attachCPU re-installs the debugger on the CPU a machine switch created.
func TestDebuggerAttachCPU(t *testing.T) {
	var none *remoteDebugger
	none.attachCPU() // nil-safe: no --debugger-port

	emu, err := newEmulator(roms.Model48K)
	if err != nil {
		t.Fatalf("newEmulator: %v", err)
	}
	d := newRemoteDebugger(emu, freePort(t), false, 16, false)
	if d == nil {
		t.Fatal("debugger did not start")
	}
	defer func() { _ = d.listener.Close() }()

	fresh, err := newEmulator(roms.Model128K)
	if err != nil {
		t.Fatalf("newEmulator: %v", err)
	}
	emu.cpu, emu.mem, emu.ula = fresh.cpu, fresh.mem, fresh.ula
	d.attachCPU()
	d.handleCommand("set-breakpoint 0000 any-bank")
	if emu.cpu.BreakpointCheck == nil || !emu.cpu.BreakpointCheck(0) {
		t.Fatal("breakpoint does not fire on the new CPU")
	}
	d.paused.Store(false)
	before := d.history.Len()
	emu.cpu.StepInstructionWithIRQ()
	if d.history.Len() == before {
		t.Error("history not recorded from the new CPU")
	}
}
