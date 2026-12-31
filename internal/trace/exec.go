//go:build linux && (arm64 || amd64)

package trace

import (
	"bytes"
	"debug/elf"
	"encoding/binary"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"testreach/internal/record"
	"testreach/internal/trace/arm"
)

// exec replaces what a process is. All its other threads are gone, silently for some.
func (t *tracer) exec(pid int) {
	former, err := eventMsg(pid)
	if err != nil {
		former = pid
	}
	th := t.thread(former)
	if th == nil {
		t.warn("process %d started a program from a thread we did not know", pid)
		th = &thread{sp: t.newSpace(pid)}
	}
	old := th.sp
	// The thread changes its number to the process's; forget the others of this process.
	delete(t.threads, former)
	for tid, o := range t.threads {
		if o.sp != old || old.tgid != pid {
			continue // the old space belongs to a parent that goes on
		}
		// A child that borrowed this memory is alive under another number.
		if g := status(tid, "Tgid"); g == pid || g == 0 {
			delete(t.threads, tid)
		}
	}
	if old.tgid == pid {
		old.proc.End()
		if old.mem != nil {
			old.mem.Close()
		}
	}
	sp := t.newSpace(pid)
	th.tid, th.sp, th.ready, th.vfork = pid, sp, true, false
	t.threads[pid] = th
	t.load(sp, old, th.script)
	th.script = nil
	t.resume(th, 0)
}

// load finds out what the process runs now and begins its record.
func (t *tracer) load(sp, old *space, script *pendingFile) {
	dir := fmt.Sprintf("/proc/%d", sp.tgid)
	exe, err := os.Readlink(dir + "/exe")
	if err != nil {
		t.warn("process %d: which program it runs is unknown: %v", sp.tgid, err)
		exe = "unknown"
	}
	exe = strings.TrimSuffix(exe, " (deleted)")
	id, err := identify(dir + "/exe")
	cmdline, err2 := os.ReadFile(dir + "/cmdline")
	if err != nil || err2 != nil {
		t.warn("process %d (%s): %v %v", sp.tgid, exe, err, err2)
	}
	args := strings.Split(strings.TrimSuffix(string(cmdline), "\x00"), "\x00")
	if id == t.self && len(args) > 1 && (args[1] == "mark" || args[1] == launchArg) {
		return // the test telling us where it ends, or our own helper, is not part of the test
	}
	f, err := os.Open(dir + "/exe")
	if err != nil {
		t.warn("process %d: read %s: %v", sp.tgid, exe, err)
		sp.proc = t.book.Start("", exe, "", args)
		sp.proc.Inherit(old.proc)
		return
	}
	sum := t.files.sum(f, exe) // closes f
	exeSHA, err := sum()
	if err != nil {
		t.warn("%v", err)
	}
	prog, warning := t.program(sp.tgid, exe)
	progID := ""
	if prog != nil {
		sp.prog, sp.bias = prog, bias(dir, prog.ix.Entry)
		progID = prog.id
	}
	sp.proc = t.book.Start(progID, exe, exeSHA, args)
	sp.proc.Inherit(old.proc)
	if warning != "" {
		sp.proc.Stick("%s", warning)
	}
	sp.proc.File(record.File{Op: record.Exec, Path: exe, Real: exe, Made: t.written[exe]}, sum)
	if t.written[exe] {
		sp.proc.Stick("started %s, which was written during the run: it may be a rebuilt program that is not watched", exe)
	}
	if prog != nil && slices.ContainsFunc(prog.ix.Funcs, func(f arm.Func) bool { return slices.Contains(f.Names, "crosscall2") }) {
		sp.proc.Env(record.EnvRead{Name: "*", Value: "unknown: C code may ask for any variable"})
	}
	maps.Copy(sp.watched, old.watched)
	t.openFiles(sp, sp.tgid == t.root)
	if interp := interpreter(dir + "/exe"); interp != "" {
		t.file(sp, sp.tgid, record.Exec, interp, true)
	}
	if script != nil {
		sp.proc.File(script.f, script.sum)
	}
}

// program finds the index of the program a process runs, if it was armed.
func (t *tracer) program(pid int, exe string) (*program, string) {
	f, err := os.Open(fmt.Sprintf("/proc/%d/exe", pid))
	if err != nil {
		return nil, fmt.Sprintf("read %s: %v", exe, err)
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, fmt.Sprintf("read %s: %v", exe, err)
	}
	if _, ok := arm.Original(f, info.Size()); !ok {
		return nil, ""
	}
	h, err := hashReader(io.NewSectionReader(f, 0, info.Size()))
	if err != nil {
		return nil, fmt.Sprintf("read %s: %v", exe, err)
	}
	ix := t.index(h, exe)
	if ix == nil {
		return nil, fmt.Sprintf("%s is armed but its index was not found: it can not run", exe)
	}
	if ix.Arch != string(hostArch) {
		return nil, fmt.Sprintf("%s was armed for %s", exe, ix.Arch)
	}
	id := t.book.Program(record.Program{Path: exe, SHA256: ix.SHA256, Main: ix.Main, NoTrap: ix.NoTrap})
	for _, fn := range ix.Funcs {
		if fn.Orig != nil && probeFor(fn.Names) != nil && !hostArch.Knows(fn.Orig) {
			t.book.ProgramWarn(id, fmt.Sprintf("%s starts with an unknown instruction: what it is asked is not seen", fn.Names[0]))
		}
	}
	return &program{id, ix}, ""
}

func (t *tracer) index(armed, exe string) *arm.Index {
	if p := t.programs[armed]; p != nil {
		return p.ix
	}
	candidates := []string{exe + arm.Suffix}
	for _, p := range t.opts.Indexes {
		more, _ := filepath.Glob(filepath.Join(p, "*"+arm.Suffix))
		candidates = append(append(candidates, p), more...)
	}
	for _, c := range candidates {
		if ix, err := arm.Load(c); err == nil && ix.ArmedSHA256 == armed {
			t.programs[armed] = &program{ix: ix}
			return ix
		}
	}
	return nil
}

// bias is how far from its link address a position independent program was loaded.
func bias(procDir string, entry uint64) uint64 {
	b, err := os.ReadFile(procDir + "/auxv")
	if err != nil {
		return 0
	}
	const atEntry = 9
	for r := bytes.NewReader(b); ; {
		var kv [2]uint64
		if binary.Read(r, binary.LittleEndian, &kv) != nil {
			return 0
		}
		if kv[0] == atEntry {
			return kv[1] - entry
		}
	}
}

// interpreter is the dynamic loader, which the kernel opens without a system call.
func interpreter(path string) string {
	f, err := elf.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	for _, p := range f.Progs {
		if p.Type == elf.PT_INTERP {
			b, err := io.ReadAll(p.Open())
			if err == nil {
				return strings.TrimRight(string(b), "\x00")
			}
		}
	}
	return ""
}
