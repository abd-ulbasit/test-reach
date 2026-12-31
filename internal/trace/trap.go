//go:build linux && (arm64 || amd64)

package trace

import (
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
	if err != nil {
		if err != syscall.ESRCH { // gone: it was killed, so the function did not run
			sp.proc.Stick("a trap could not be read: %v", err)
		}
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
		return false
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
	if _, err := sp.mem.WriteAt(fn.Orig[:len(hostArch.Trap())], int64(addr)); err != nil {
		sp.proc.Stick("%s: trap could not be removed: %v", fn.Names[0], err)
		return false
	}
	sp.restored[i] = true
	t.marker.lastHit()
	if hostArch == isa.AMD64 {
		t.setRegs(th, &cpu, &r)
	}
	return true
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
