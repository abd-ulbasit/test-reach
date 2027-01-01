//go:build linux && (arm64 || amd64)

// The scan of stacks, asked about memory that the test made itself. The recorded programs of
// the other tests are stopped at places that nobody chooses, so they show most of these only
// sometimes.
package trace

import (
	"debug/dwarf"
	"debug/elf"
	"encoding/binary"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"testing"

	"testreach/internal/trace/arm"
	"testreach/internal/trace/isa"
)

// fake is a program with four functions, and memory that is a plain file.
type fake struct {
	t  *testing.T
	sp *space
}

const codeA, codeB, codeMore, codeEnd = 0x1000, 0x1100, 0x1200, 0x1300

func newFake(t *testing.T) *fake {
	mem, err := os.Create(t.TempDir() + "/mem")
	if err != nil {
		t.Fatal(err)
	}
	mem.Truncate(1 << 17)
	ix := &arm.Index{Arch: string(hostArch), TextEnd: codeEnd, Vars: map[string]uint64{"runtime.allgs": 0x2000},
		Funcs: []arm.Func{{Addr: codeA, Names: []string{"a"}}, {Addr: codeB, Names: []string{"b"}},
			{Addr: codeMore, Names: []string{"runtime.morestack"}}}}
	return &fake{t, &space{tgid: os.Getpid(), mem: mem, prog: &program{ix: ix}}}
}

func (f *fake) put(at uint64, words ...uint64) {
	for i, w := range words {
		if err := store(f.sp.mem, at+uint64(8*i), w); err != nil {
			f.t.Fatal(err)
		}
	}
}

// g writes a goroutine at at, with the given stack, stack pointer and state.
func (f *fake) g(at, lo, hi, m, sp, pc, status uint64) {
	f.put(at+gLo, lo, hi)
	f.put(at+gM, m)
	f.put(at+gSchedSP, sp, pc)
	f.put(at+gStatus, status)
}

// call writes a call instruction that ends just before at.
func (f *fake) call(at uint64) {
	code := []byte{0xe8, 0, 0, 0, 0}
	if hostArch == isa.ARM64 {
		code = binary.LittleEndian.AppendUint32(nil, 0x94000000)
	}
	f.sp.mem.WriteAt(code, int64(at)-int64(len(code)))
}

func (f *fake) found(s *stackScan) (out []string) {
	for i := range s.found {
		out = append(out, f.sp.prog.ix.Funcs[i].Names...)
	}
	slices.Sort(out)
	return out
}

func (f *fake) scan() *stackScan { return &stackScan{sp: f.sp, found: map[int]bool{}} }

// A call may be the last thing in its function: then the way back is the next function's start.
func TestACallAtTheEndOfAFunctionCountsForIt(t *testing.T) {
	f := newFake(t)
	f.call(codeB)
	f.put(0x8000, codeB)
	s := f.scan()
	s.stack(0x8000, 0x8008, false)
	if got := f.found(s); !slices.Equal(got, []string{"a"}) {
		t.Errorf("found %q", got)
	}
}

// While a stack moves, or while nobody knows where its thread is, the whole of it is read.
func TestAStackInDoubtIsReadWhole(t *testing.T) {
	for name, status := range map[string]uint32{"being moved": statusCopyStack, "running on no thread": statusRunning} {
		f := newFake(t)
		f.put(0x8000, codeA+8) // below the stack pointer, and behind no call
		s := f.scan()
		s.goroutine(&goroutine{lo: 0x8000, hi: 0x9000, sp: 0x8800, status: status})
		if got := f.found(s); !slices.Equal(got, []string{"a"}) {
			t.Errorf("%s: found %q", name, got)
		}
	}
}

// The scheduler runs on a stack of its own, which belongs to no goroutine in the list.
func TestTheSchedulersStackIsRead(t *testing.T) {
	f := newFake(t)
	const list, g, m, g0 = 0x3000, 0x4000, 0x5000, 0x6000
	f.put(0x2000, list, 1)
	f.put(list, g)
	f.g(g, 0x8000, 0x9000, m, 0x9000, 0, 4)
	f.put(m, g0)
	f.g(g0, 0xa000, 0xb000, 0, 0xaff0, codeA, 0)
	f.put(0xaff0, codeB+8)
	if got := (&tracer{}).running(f.sp, nil); !slices.Equal(got, []string{"a", "b"}) {
		t.Errorf("running: %q", got)
	}
}

func TestTooManyGoroutinesAreAnError(t *testing.T) {
	f := newFake(t)
	f.put(0x2000, 0x3000, 1<<22+1)
	if gs, err := f.scan().goroutines(); err == nil {
		t.Errorf("%d goroutines and no error", len(gs))
	}
}

// stopped starts a program and stops it before its first instruction.
func stopped(t *testing.T, c *exec.Cmd) int {
	runtime.LockOSThread() // only the thread that attached may ask
	c.SysProcAttr = &syscall.SysProcAttr{Ptrace: true}
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		c.Process.Kill()
		c.Wait()
		runtime.UnlockOSThread()
	})
	var ws syscall.WaitStatus
	if _, err := syscall.Wait4(c.Process.Pid, &ws, 0, nil); err != nil || !ws.Stopped() {
		t.Fatalf("%v %v", ws, err)
	}
	return c.Process.Pid
}

// A function that finds its stack too small has not yet put the way back on it. On ARM only a
// register says who called, while the thread is in runtime.morestack.
func TestRegistersAreReadWhileAStackGrows(t *testing.T) {
	tid := stopped(t, exec.Command("/bin/sleep", "60"))
	var r syscall.PtraceRegs
	if err := regs(ptraceGetRegSet, tid, &r); err != nil {
		t.Fatal(err)
	}
	c := toCPU(&r)
	c.PC, c.R[3] = codeMore, codeA+8
	c.R[30], c.R[14], c.R[28] = 0, 0, 0
	fromCPU(&c, &r)
	if err := regs(ptraceSetRegSet, tid, &r); err != nil {
		t.Fatal(err)
	}
	f := newFake(t)
	s := f.scan()
	s.thread(tid, nil)
	if got := f.found(s); !slices.Contains(got, "a") {
		t.Errorf("the caller is missing: %q", got)
	}
}

// The places inside the runtime's structures, against what the compiler says about them.
func TestTheRecordersOffsetsAreTheRuntimes(t *testing.T) {
	f, err := elf.Open(os.Getenv("REACH_TD") + "/straight")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	d, err := f.DWARF()
	if err != nil {
		t.Fatal(err)
	}
	offs := map[string]int{}
	for rd := d.Reader(); ; {
		e, err := rd.Next()
		if err != nil || e == nil {
			break
		}
		name, _ := e.Val(dwarf.AttrName).(string)
		if e.Tag != dwarf.TagStructType || !strings.HasPrefix(name, "runtime.g") && name != "runtime.m" {
			continue
		}
		typ, err := d.Type(e.Offset)
		if err != nil {
			t.Fatal(err)
		}
		for _, fl := range typ.(*dwarf.StructType).Field {
			offs[name+"."+fl.Name] = int(fl.ByteOffset)
		}
	}
	sched := offs["runtime.g.sched"]
	for _, c := range []struct {
		name      string
		got, want int
	}{
		{"stack", gLo, offs["runtime.g.stack"]}, {"m", gM, offs["runtime.g.m"]},
		{"sched.sp", gSchedSP, sched + offs["runtime.gobuf.sp"]}, {"sched.pc", gSchedPC, sched + offs["runtime.gobuf.pc"]},
		{"sched.lr", gSchedLR, sched + offs["runtime.gobuf.lr"]}, {"syscallsp", gSyscallSP, offs["runtime.g.syscallsp"]},
		{"syscallpc", gSyscallPC, offs["runtime.g.syscallpc"]}, {"atomicstatus", gStatus, offs["runtime.g.atomicstatus"]},
		{"m.g0", 0, offs["runtime.m.g0"]},
	} {
		if c.got != c.want {
			t.Errorf("%s is at %d, the recorder reads %d", c.name, c.want, c.got)
		}
	}
	if gSize < gStatus+8 {
		t.Errorf("only %d bytes of a goroutine are read", gSize)
	}
}
