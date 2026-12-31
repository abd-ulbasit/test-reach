//go:build linux && (arm64 || amd64)

package trace

import (
	"fmt"
	"os"
	"syscall"

	"testreach/internal/trace/isa"
)

// trap handles a SIGTRAP. It reports false if the signal is to be delivered to the program.
func (t *tracer) trap(th *thread) bool {
	sp := th.sp
	if sp.prog == nil {
		return false
	}
	var r syscall.PtraceRegs
	code, err := sigCode(th.tid)
	if err == nil {
		err = regs(ptraceGetRegSet, th.tid, &r)
	}
	if err == syscall.ESRCH {
		return true // gone: it was killed, so there is nothing to deliver a signal to
	}
	if err != nil {
		t.lost(th, "a trap could not be read: %v", err)
		return false
	}
	if code <= 0 {
		return t.keepHandler(th, &r)
	}
	cpu := toCPU(&r)
	addr := hostArch.TrapAddr(cpu.PC)
	ix := sp.prog.ix
	i := ix.Entries(addr - sp.bias)
	if i < 0 || ix.Funcs[i].Orig == nil {
		return false // a trap instruction of the program's own
	}
	fn := &ix.Funcs[i]
	sp.proc.Hit(fn.Names...)
	if !sp.prog.typesByName && listsTypes(fn.Names) {
		sp.proc.Stick("types may be looked up by name, and reflect.typesByString can not be watched")
	}
	cpu.PC = addr
	if probe := probeFor(fn.Names); probe != nil && hostArch.Knows(fn.Orig) {
		// The trap stays, so the next call stops again and no thread can slip past.
		probe(t, sp, &cpu)
		mem := isa.Mem{
			Load:  func(a uint64) (uint64, error) { return load(sp.mem, a) },
			Store: func(a, v uint64) error { return store(sp.mem, a, v) },
		}
		if err := hostArch.First(fn.Orig, addr, &cpu, mem); err == nil {
			t.setRegs(th, &cpu, &r)
			return true
		}
		sp.proc.Stick("%s: first instruction could not be run, later calls are not seen", fn.Names[0])
	}
	// Put back only the trap's own bytes. A second thread that was stopped by the same
	// trap comes through here too, and writing again changes nothing.
	if err := t.unplant(th, fn.Orig[:len(hostArch.Trap())], addr); err != nil {
		t.lost(th, "%s: trap could not be removed: %v", fn.Names[0], err)
		return false
	}
	sp.restored[i] = true
	t.marker.lastHit()
	if hostArch == isa.AMD64 {
		t.setRegs(th, &cpu, &r)
	}
	return true
}

// unplant writes the original bytes back. If the memory handle fails, a fresh one through
// the stopped thread is tried once.
func (t *tracer) unplant(th *thread, orig []byte, addr uint64) error {
	_, err := th.sp.mem.WriteAt(orig, int64(addr))
	if err == nil {
		return nil
	}
	fresh, openErr := openMem(th.tid)
	if openErr != nil {
		return fmt.Errorf("%w (and reopening: %v)", err, openErr)
	}
	th.sp.mem.Close()
	th.sp.mem = fresh
	if _, again := fresh.WriteAt(orig, int64(addr)); again != nil {
		return fmt.Errorf("%w (and again: %v)", err, again)
	}
	th.sp.proc.Stick("the memory handle of the process had to be opened again: %v", err)
	return nil
}

// lost reports a failure that is likely to kill the program, on stderr as well: the record
// that holds the warning may never be written.
func (t *tracer) lost(th *thread, format string, a ...any) {
	msg := fmt.Sprintf("process %d thread %d: ", th.sp.tgid, th.tid) + fmt.Sprintf(format, a...)
	fmt.Fprintln(os.Stderr, "reach record:", msg)
	th.sp.proc.Stick("%s", msg)
}

func (t *tracer) setRegs(th *thread, cpu *isa.CPU, r *syscall.PtraceRegs) {
	fromCPU(cpu, r)
	if err := regs(ptraceSetRegSet, th.tid, r); err != nil && err != syscall.ESRCH {
		th.sp.proc.Stick("registers of thread %d could not be set: %v", th.tid, err)
	}
}

// rearm puts the traps back that were removed.
func (t *tracer) rearm(sp *space) {
	if sp.prog == nil {
		return
	}
	for i := range sp.restored {
		a := sp.prog.ix.Funcs[i].Addr + sp.bias
		if _, err := sp.mem.WriteAt(hostArch.Trap(), int64(a)); err != nil {
			sp.proc.Stick("a trap could not be put back, later calls are not seen: %v", err)
		}
	}
	clear(sp.restored)
}
