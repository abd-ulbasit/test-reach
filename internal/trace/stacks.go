//go:build linux && (arm64 || amd64)

package trace

import (
	"fmt"
	"slices"
	"strings"
	"syscall"

	"testreach/internal/trace/isa"
)

// Offsets inside runtime.g for go1.26 and go1.27, checked by TestOffsets.
const (
	gLo, gHi, gM, gSchedSP, gSchedPC, gSchedLR = 0, 8, 48, 56, 64, 88
	gSyscallSP, gSyscallPC, gStatus, gSize     = 104, 112, 144, 152

	statusRunning, statusDead, statusCopyStack, scanBit = 2, 6, 8, 0x1000
)

type goroutine struct {
	lo, hi, m, sp, pc, lr, syssp, syspc uint64
	status                              uint32
	threadSP                            []uint64
	interrupted                         bool // a thread is just now being taken away from it
}

// stackScan collects the functions that are still running in one stopped process.
type stackScan struct {
	sp    *space
	found map[int]bool
}

// running names every function that some goroutine or thread is inside of. Too many is
// harmless, a missing one would let a test be skipped.
func (t *tracer) running(sp *space, tids []int) []string {
	s := &stackScan{sp: sp, found: map[int]bool{}}
	gs, err := s.goroutines()
	if err != nil {
		sp.proc.Stick("the goroutines could not be listed, running functions are unknown: %v", err)
	}
	for _, tid := range tids {
		s.thread(tid, gs)
	}
	m := map[uint64]bool{}
	for _, g := range gs {
		s.goroutine(g)
		m[g.m] = true
	}
	for p := range m { // the stacks the scheduler runs on: m.g0 is at offset 0
		if g0p, err := load(sp.mem, p); p != 0 && err == nil {
			if g0, err := s.g(g0p); err == nil && g0.sp >= g0.lo && g0.sp < g0.hi {
				s.code(g0.pc)
				s.stack(g0.sp, g0.hi, true)
			}
		}
	}
	var names []string
	for i := range s.found {
		names = append(names, sp.prog.ix.Funcs[i].Names...)
	}
	slices.Sort(names)
	return names
}

func (s *stackScan) g(addr uint64) (*goroutine, error) {
	var b [gSize]byte
	if _, err := read(s.sp.mem, addr, b[:]); err != nil {
		return nil, err
	}
	return &goroutine{lo: le(b[gLo:]), hi: le(b[gHi:]), m: le(b[gM:]), sp: le(b[gSchedSP:]), pc: le(b[gSchedPC:]),
		lr: le(b[gSchedLR:]), syssp: le(b[gSyscallSP:]), syspc: le(b[gSyscallPC:]),
		status: uint32(le(b[gStatus:])) &^ scanBit}, nil
}

func (s *stackScan) goroutines() ([]*goroutine, error) {
	a := s.sp.prog.ix.Vars["runtime.allgs"] + s.sp.bias
	ptr, err := load(s.sp.mem, a)
	if err != nil {
		return nil, err
	}
	n, err := load(s.sp.mem, a+8)
	if err != nil {
		return nil, err
	}
	if n > 1<<22 {
		return nil, fmt.Errorf("there are %d of them", n)
	}
	list := make([]byte, 8*n)
	if _, err := read(s.sp.mem, ptr, list); n > 0 && err != nil {
		return nil, err
	}
	var out []*goroutine
	for i := range n {
		g, err := s.g(le(list[8*i:]))
		if err != nil {
			return out, err
		}
		if g.status != statusDead && g.lo != 0 {
			out = append(out, g)
		}
	}
	return out, nil
}

// thread notes where a thread is. If it is not on a goroutine's stack it is on one of the
// runtime's own, which is scanned here.
func (s *stackScan) thread(tid int, gs []*goroutine) {
	var r syscall.PtraceRegs
	if err := regs(ptraceGetRegSet, tid, &r); err != nil {
		if err != syscall.ESRCH {
			s.sp.proc.Stick("registers of thread %d could not be read: %v", tid, err)
		}
		return
	}
	c := toCPU(&r)
	s.code(c.PC)
	interrupted := s.interrupting(c.PC)
	if lr, ok := linkRegister(&c); ok {
		s.code(lr)
		interrupted = interrupted || s.interrupting(lr)
	}
	if interrupted || s.growing(c.PC) {
		// The place to go back to may be in a register only: just after the start of
		// asyncPreempt and just before its end, and on ARM in R3 while a function asks for a
		// larger stack.
		for _, v := range c.R {
			s.code(v)
		}
	}
	for _, g := range gs {
		if c.SP >= g.lo && c.SP < g.hi {
			g.threadSP = append(g.threadSP, c.SP)
			g.interrupted = g.interrupted || interrupted
			return
		}
	}
	if g, err := s.g(hostArch.GReg(&c)); err == nil && c.SP >= g.lo && c.SP < g.hi && g.hi-g.lo < 1<<24 {
		s.stack(c.SP, g.hi, true) // holds the registers of code a signal stopped, too
		return
	}
	s.stack(c.SP, c.SP+64<<10, true)
}

func (s *stackScan) goroutine(g *goroutine) {
	low := g.hi
	for _, sp := range append([]uint64{g.sp, g.syssp}, g.threadSP...) {
		if sp >= g.lo && sp < low {
			low = sp
		}
	}
	// The saved places are not return addresses: a preempted function stopped anywhere.
	s.code(g.pc)
	s.code(g.lr)
	if g.syssp != 0 {
		s.code(g.syspc)
	}
	moving := g.status == statusCopyStack || g.status == statusRunning && len(g.threadSP) == 0
	if low == g.hi || moving {
		low = g.lo
	}
	s.stack(low, g.hi, moving || g.interrupted || s.interrupting(g.pc) || s.interrupting(g.lr))
}

// interrupting tells whether an address is in a function that the runtime put into the middle of
// another one. Then the stack below it holds an address that follows no call.
func (s *stackScan) interrupting(a uint64) bool {
	ix := s.sp.prog.ix
	if a < s.sp.bias {
		return false
	}
	i := ix.At(a - s.sp.bias)
	return i >= 0 && interrupts(ix.Funcs[i].Names[0])
}

// growing tells whether an address is in the code that a function calls when its stack is too small.
func (s *stackScan) growing(a uint64) bool {
	ix := s.sp.prog.ix
	i := ix.At(a - s.sp.bias)
	return i >= 0 && strings.HasPrefix(ix.Funcs[i].Names[0], "runtime.morestack")
}

// code notes the function that holds an address.
func (s *stackScan) code(a uint64) {
	ix := s.sp.prog.ix
	if a >= s.sp.bias {
		if i := ix.At(a - s.sp.bias); i >= 0 {
			s.found[i] = true
		}
	}
}

// stack reads from lo to hi. A word that points behind a call is a return address. A stack
// with a function that was interrupted anywhere (by preemption or a fault) holds addresses
// that follow no call, so there every word that points into the code counts.
func (s *stackScan) stack(lo, hi uint64, all bool) {
	lo &^= 7
	if hi <= lo {
		return
	}
	b := make([]byte, hi-lo)
	n, err := read(s.sp.mem, lo, b)
	if err != nil && n == 0 {
		s.sp.proc.Stick("a stack could not be read: %v", err)
		return
	}
	ix, bias := s.sp.prog.ix, s.sp.bias
	var words []uint64
	for i := 0; i+8 <= n; i += 8 {
		w := le(b[i:]) - bias
		j := ix.At(w)
		if j < 0 {
			continue
		}
		words = append(words, w)
		all = all || interrupts(ix.Funcs[j].Names[0]) && w != ix.Funcs[j].Addr
	}
	for _, w := range words {
		var before [8]byte
		read(s.sp.mem, w+bias-8, before[:])
		if after := s.afterCall(before[:]); after || all {
			if after {
				s.code(w + bias - 1) // the call may be the last thing in its function
			}
			if all {
				s.code(w + bias)
			}
		}
	}
}

func (s *stackScan) afterCall(before []byte) bool {
	return isa.Arch(s.sp.prog.ix.Arch).AfterCall(before)
}

func interrupts(name string) bool {
	n := strings.TrimSuffix(name, ".abi0")
	return n == "runtime.asyncPreempt" || n == "runtime.sigpanic" || strings.HasPrefix(n, "runtime.debugCall")
}
