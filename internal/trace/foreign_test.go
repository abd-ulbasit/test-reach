//go:build linux && (arm64 || amd64)

package trace

import (
	"os"
	"os/exec"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"unsafe"

	"testreach/internal/trace/book"
)

const foreignArg = "__reach_test_foreign"

// The child stops itself for one call as the recorder's filter stops a call in 32 bit mode. A
// real one needs a second program for another processor, which not every machine can run.
func init() {
	if len(os.Args) != 2 || os.Args[1] != foreignArg {
		return
	}
	runtime.LockOSThread()
	f := []syscall.SockFilter{{Code: 0x20}, {Code: 0x15, K: uint32(syscall.SYS_GETPPID), Jf: 1},
		{Code: 0x06, K: retTrace | foreignCall}, {Code: 0x06, K: retAllow}}
	prog := syscall.SockFprog{Len: uint16(len(f)), Filter: &f[0]}
	syscall.RawSyscall(syscall.SYS_PRCTL, 38, 1, 0) // no new privileges
	if _, _, e := syscall.RawSyscall(syscall.SYS_PRCTL, 22, 2, uintptr(unsafe.Pointer(&prog))); e != 0 {
		os.Exit(3)
	}
	syscall.RawSyscall(syscall.SYS_GETPPID, 0, 0, 0)
	os.Exit(0)
}

func TestACallIn32BitModeIsAWarning(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	tid := stopped(t, exec.Command(self, foreignArg))
	if err := syscall.PtraceSetOptions(tid, oTraceSeccomp|oExitKill); err != nil {
		t.Fatal(err)
	}
	b := book.New("r", book.Begin{})
	sp := &space{tgid: tid, proc: b.Start("", "/x", "", nil)}
	for sig := 0; ; {
		var ws syscall.WaitStatus
		if err := syscall.PtraceCont(tid, sig); err != nil {
			t.Fatal(err)
		}
		if _, err := syscall.Wait4(tid, &ws, 0, nil); err != nil || !ws.Stopped() {
			t.Fatalf("the child did not stop for its call: %v %v", ws, err)
		}
		if int(ws)>>16 == eventSeccomp {
			break
		}
		if sig = int(ws.StopSignal()); sig == int(syscall.SIGTRAP) {
			sig = 0
		}
	}
	(&tracer{book: b}).syscall(&thread{tid: tid, sp: sp})
	if w := oneRecord(b).Warnings; len(w) != 1 || !strings.Contains(w[0], "32 bit") {
		t.Errorf("warnings: %q", w)
	}
}
