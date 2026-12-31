//go:build linux && (arm64 || amd64)

package trace

import (
	"os/exec"
	"runtime"
	"syscall"
	"testing"
)

// The kernel writes the answer of a ptrace call into memory that we name. If the stack moved
// between naming it and the call, the answer would land in the old stack and we would read
// zeros: a trap of ours would look like a signal that somebody sent and kill the program, or
// the arguments of a system call would be lost and with them the name of a file.
//
// The stack moves when a call needs more of it. So this asks from many depths, each time after
// a garbage collection has made the stack small again.
func TestAnswersArriveWhenTheStackMoves(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	c := exec.Command("sleep", "600")
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { c.Process.Kill(); c.Wait() }()
	pid := c.Process.Pid
	if err := ptrace(ptraceSeize, pid, 0, oExitKill); err != nil {
		t.Fatalf("attach: %v", err)
	}
	if err := ptrace(ptraceInterrupt, pid, 0, 0); err != nil {
		t.Fatal(err)
	}
	var ws syscall.WaitStatus
	if _, err := syscall.Wait4(pid, &ws, syscall.WALL, nil); err != nil || !ws.Stopped() {
		t.Fatalf("stop: %v %v", ws, err)
	}
	const stopCode = eventStop<<8 | int32(syscall.SIGTRAP)
	badCode, badRegs := 0, 0
	const depths = 1200
	for depth := range depths {
		runtime.GC()
		atDepth(depth, func() {
			if code, err := sigCode(pid); err != nil || code != stopCode {
				badCode++
			}
		})
		runtime.GC()
		atDepth(depth, func() {
			var r syscall.PtraceRegs
			if err := regs(ptraceGetRegSet, pid, &r); err != nil || toCPU(&r).PC == 0 {
				badRegs++
			}
		})
	}
	if badCode+badRegs > 0 {
		t.Errorf("of %d calls each, %d signal codes and %d register sets were lost", depths, badCode, badRegs)
	}
}

//go:noinline
func atDepth(n int, f func()) byte {
	var pad [16]byte
	if n == 0 {
		f()
		return pad[0]
	}
	return atDepth(n-1, f) + pad[n%16]
}
