//go:build linux && (arm64 || amd64)

package trace

import (
	"encoding/binary"
	"fmt"
	"syscall"

	"testreach/internal/trace/isa"
)

// keepHandler is for a SIGTRAP that somebody sent. A trap that is hit while SIGTRAP is
// blocked, as it is inside every Go signal handler, makes the kernel reset the program's
// SIGTRAP handler to the default, which would now kill it. In that case the handler is put
// back by making the thread call rt_sigaction, and the signal is sent again. It reports
// true if it did that, so that this delivery is dropped.
func (t *tracer) keepHandler(th *thread, r *syscall.PtraceRegs) bool {
	const trapBit = 1 << (uint(syscall.SIGTRAP) - 1)
	caught, ok1 := statusMask(th.tid, "SigCgt")
	ignored, ok2 := statusMask(th.tid, "SigIgn")
	if !ok1 || !ok2 || caught&trapBit != 0 || ignored&trapBit != 0 {
		return false
	}
	if err := restoreHandler(th, *r); err != nil {
		th.sp.proc.Stick("a SIGTRAP arrived and the program's handler for it could not be put back: %v", err)
		return false
	}
	if err := syscall.Tgkill(status(th.tid, "Tgid"), th.tid, syscall.SIGTRAP); err != nil {
		th.sp.proc.Stick("a SIGTRAP could not be sent again: %v", err)
	}
	return true
}

func restoreHandler(th *thread, saved syscall.PtraceRegs) error {
	sp := th.sp
	v := sp.prog.ix.Vars
	call, err := findSyscall(sp, v["runtime.rt_sigaction"]+sp.bias)
	if err != nil || v["runtime.sigtramp"] == 0 {
		return fmt.Errorf("the code for it was not found: %v", err)
	}
	// struct sigaction: handler, flags, restorer, mask. The flags are those Go uses.
	const saSiginfo, saRestorer, saOnstack, saRestart = 4, 0x04000000, 0x08000000, 0x10000000
	act := make([]byte, 32)
	binary.LittleEndian.PutUint64(act, v["runtime.sigtramp"]+sp.bias)
	binary.LittleEndian.PutUint64(act[8:], saSiginfo|saOnstack|saRestart)
	if a := v["runtime.sigreturn__sigaction"]; a != 0 {
		binary.LittleEndian.PutUint64(act[8:], saSiginfo|saOnstack|saRestart|saRestorer)
		binary.LittleEndian.PutUint64(act[16:], a+sp.bias)
	}
	binary.LittleEndian.PutUint64(act[24:], ^uint64(0))
	cpu := toCPU(&saved)
	at := (cpu.SP - 256) &^ 15
	old := make([]byte, len(act))
	if _, err := read(sp.mem, at, old); err != nil {
		return err
	}
	if _, err := sp.mem.WriteAt(act, int64(at)); err != nil {
		return err
	}
	defer sp.mem.WriteAt(old, int64(at))
	setSyscall(&cpu, sysRtSigaction, [4]uint64{uint64(syscall.SIGTRAP), at, 0, 8})
	cpu.PC = call
	r := saved
	fromCPU(&cpu, &r)
	if err := regs(ptraceSetRegSet, th.tid, &r); err != nil {
		return err
	}
	defer regs(ptraceSetRegSet, th.tid, &saved)
	if err := ptrace(syscall.PTRACE_SINGLESTEP, th.tid, 0, 0); err != nil {
		return err
	}
	var ws syscall.WaitStatus
	if _, err := syscall.Wait4(th.tid, &ws, syscall.WALL, nil); err != nil || !ws.Stopped() {
		return fmt.Errorf("the thread did not come back: %v %v", ws, err)
	}
	return nil
}

// findSyscall looks for the system call instruction inside a function.
func findSyscall(sp *space, fn uint64) (uint64, error) {
	code := make([]byte, 128)
	if _, err := read(sp.mem, fn, code); err != nil {
		return 0, err
	}
	insn, step := []byte{0x0f, 0x05}, 1
	if hostArch == isa.ARM64 {
		insn, step = []byte{0x01, 0x00, 0x00, 0xd4}, 4
	}
	for i := 0; i+len(insn) <= len(code); i += step {
		if string(code[i:i+len(insn)]) == string(insn) {
			return fn + uint64(i), nil
		}
	}
	return 0, fmt.Errorf("no system call instruction at %#x", fn)
}

// statusMask reads a signal set from /proc/TID/status.
func statusMask(tid int, field string) (uint64, bool) {
	return statusValue(tid, field, 16)
}
