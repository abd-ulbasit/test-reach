//go:build linux

package trace_test

import (
	"debug/dwarf"
	"debug/elf"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"testreach/internal/record"
)

func TestConnections(t *testing.T) {
	r := newRun(t)
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	sock := r.dir + "/s.sock"
	r.record([]string{"-name", "n"}, r.armed("conn"), l.Addr().String(), sock)
	r.noWarnings()
	p := r.one(r.named("n"), "conn")
	got := map[string]bool{}
	for _, c := range p.Conns {
		got[c.Addr] = c.Recorded
	}
	f := strings.Fields(r.out[strings.Index(r.out, "result"):])
	for addr, rec := range map[string]bool{f[1]: true, sock: true, l.Addr().String(): false, "127.0.0.1:9": false, "127.0.0.1:11": false} {
		if v, ok := got[addr]; !ok || v != rec {
			t.Errorf("%s: recorded=%v seen=%v, want %v in %v", addr, v, ok, rec, got)
		}
	}
}

func TestAssembly(t *testing.T) {
	r := newRun(t)
	r.record([]string{"-name", "n"}, r.armed("asm"))
	r.noWarnings()
	p := r.one(r.named("n"), "asm")
	if !slices.ContainsFunc(p.Hit, func(s string) bool { return strings.HasPrefix(s, "main.addAsm") }) {
		t.Errorf("assembly function: %v", p.Hit)
	}
	if slices.ContainsFunc(p.Hit, func(s string) bool { return strings.HasPrefix(s, "main.unused") }) {
		t.Errorf("unused assembly function was entered")
	}
	if !strings.Contains(r.out, "result 4950") {
		t.Errorf("output: %s", r.out)
	}
}

func TestRealSigtrap(t *testing.T) {
	r := newRun(t)
	r.record(nil, r.armed("sig"))
	r.noWarnings()
	if !strings.Contains(r.out, "result 5") {
		t.Errorf("output: %s", r.out)
	}
}

func TestExecFromOtherThread(t *testing.T) {
	r := newRun(t)
	r.record([]string{"-name", "n"}, r.armed("reexec"))
	r.noWarnings()
	var hit []string
	for _, p := range procs(r.named("n"), "reexec") {
		hit = append(hit, p.Hit...)
	}
	want(t, "hit", hit, "main.secondLife", "main.main")
	if !strings.Contains(r.out, "result second") {
		t.Errorf("output: %s", r.out)
	}
}

func TestShellMarks(t *testing.T) {
	r := newRun(t)
	p, bin := r.armed("straight"), env(t, "REACH_BIN")
	script := bin + " mark -setup boot && " + p + " && " + bin + " mark -status fail -wait 3s one && true"
	r.record(nil, "/bin/sh", "-c", script)
	r.noWarnings()
	if len(r.recs) != 3 || !r.named("boot").Setup || r.named("one").Status != record.Fail {
		t.Fatalf("%+v", r.recs)
	}
	want(t, "one", r.one(r.named("one"), "straight").Hit, "main.alpha")
	for _, rec := range r.recs {
		if len(procs(rec, filepath.Base(bin))) != 0 {
			t.Errorf("reach mark must not be recorded")
		}
	}
}

func TestNotArmedProgramIsNotLookedInside(t *testing.T) {
	r := newRun(t)
	r.record([]string{"-name", "n"}, filepath.Join(env(t, "REACH_TD"), "straight"))
	p := r.one(r.named("n"), "straight")
	if p.Program != "" || len(p.Hit) != 0 {
		t.Errorf("%+v", p)
	}
}

func TestStrippedIsRefused(t *testing.T) {
	bin, td := env(t, "REACH_BIN"), env(t, "REACH_TD")
	out, err := exec.Command(bin, "arm", td+"/stripped", "-o", t.TempDir()+"/x").CombinedOutput()
	if err == nil || !strings.Contains(string(out), "symbol table") {
		t.Fatalf("%v %s", err, out)
	}
}

func TestKilledRecorderLeavesIncomplete(t *testing.T) {
	r := newRun(t)
	out := r.dir + "/out"
	c := exec.Command(env(t, "REACH_BIN"), "record", "-o", out, "--", "/bin/sh", "-c", "echo $$ > "+r.dir+"/pid; sleep 30")
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	var pid []byte
	for range 500 {
		if pid, _ = os.ReadFile(r.dir + "/pid"); len(pid) > 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	c.Process.Kill()
	c.Wait()
	if _, err := record.ReadDir(out); err == nil || !strings.Contains(err.Error(), "incomplete") {
		t.Errorf("reader: %v", err)
	}
	for range 200 {
		b, err := os.ReadFile("/proc/" + strings.TrimSpace(string(pid)) + "/status")
		if err != nil || strings.Contains(string(b), "State:\tZ") {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Errorf("child is still alive")
}

// TestOffsets checks the stack layout the recorder assumes against the debug information
// of the test programs, so a new Go version can not shift it silently.
func TestOffsets(t *testing.T) {
	f, err := elf.Open(env(t, "REACH_TD") + "/straight")
	if err != nil {
		t.Fatal(err)
	}
	d, err := f.DWARF()
	if err != nil {
		t.Fatal(err)
	}
	offs := map[string]map[string]int64{}
	rd := d.Reader()
	for {
		e, err := rd.Next()
		if err != nil || e == nil {
			break
		}
		if e.Tag != dwarf.TagStructType {
			continue
		}
		name, _ := e.Val(dwarf.AttrName).(string)
		if name != "runtime.g" && name != "runtime.gobuf" && name != "runtime.m" {
			continue
		}
		typ, err := d.Type(e.Offset)
		if err != nil {
			t.Fatal(err)
		}
		offs[name] = map[string]int64{}
		for _, fl := range typ.(*dwarf.StructType).Field {
			offs[name][fl.Name] = fl.ByteOffset
		}
	}
	g, b := offs["runtime.g"], offs["runtime.gobuf"]
	for _, c := range []struct {
		name      string
		got, want int64
	}{
		{"g.stack", g["stack"], 0}, {"g.m", g["m"], 48}, {"g.sched.sp", g["sched"] + b["sp"], 56},
		{"g.sched.pc", g["sched"] + b["pc"], 64}, {"g.sched.lr", g["sched"] + b["lr"], 88},
		{"g.syscallsp", g["syscallsp"], 104}, {"g.syscallpc", g["syscallpc"], 112},
		{"g.atomicstatus", g["atomicstatus"], 144}, {"m.g0", offs["runtime.m"]["g0"], 0},
	} {
		if c.got != c.want {
			t.Errorf("%s at %d, the recorder reads %d", c.name, c.got, c.want)
		}
	}
}

// TestHeldFiles: a file opened or mapped before a mark can be read after it with no call
// that stops the program.
func TestHeldFiles(t *testing.T) {
	r := newRun(t)
	for _, f := range []string{"w/open", "w/mapped", "w/dir/x", "w/shell"} {
		os.MkdirAll(filepath.Dir(r.dir+"/"+f), 0o755)
		os.WriteFile(r.dir+"/"+f, []byte("content of "+f), 0o644)
	}
	d, bin, p := r.dir+"/w", env(t, "REACH_BIN"), r.armed("held")
	r.record(nil, "/bin/sh", "-c", "exec 3<"+d+"/shell; "+p+" "+d+"; "+bin+" mark last")
	r.noWarnings()
	after := r.one(r.named("after"), "held")
	for op, path := range map[record.Op]string{record.Open: d + "/open", record.List: d + "/dir"} {
		if !opened(after, op, path) {
			t.Errorf("%s %s is missing after the mark: %+v", op, path, after.Files)
		}
	}
	if !opened(after, record.Open, d+"/mapped") {
		t.Errorf("mapped file is missing: %+v", after.Files)
	}
	for _, rec := range r.recs[1:] {
		if !opened(r.one(rec, "dash"), record.Open, d+"/shell") {
			t.Errorf("record %q: the shell, which is not looked inside, holds a file", rec.Name)
		}
	}
	if opened(after, record.Open, p) {
		t.Errorf("the program runs, but it did not read its own file: %+v", after.Files)
	}
	own := newRun(t)
	os.MkdirAll(own.dir+"/w/dir", 0o755)
	for _, f := range []string{"open", "mapped"} {
		os.WriteFile(own.dir+"/w/"+f, []byte("text"), 0o644)
	}
	p = own.armed("held")
	own.record(nil, p, own.dir+"/w", "self")
	if after := own.one(own.named("after"), "held"); !opened(after, record.Open, p) {
		t.Errorf("the program has its own file mapped as data: %+v", after.Files)
	}
}

// TestWatched: asking to be told about changes is a look at the path, nothing more.
func TestWatched(t *testing.T) {
	r := newRun(t)
	r.record([]string{"-name", "n"}, r.armed("watch"), r.dir+"/there", r.dir+"/gone")
	r.noWarnings()
	p := r.one(r.named("n"), "watch")
	if !opened(p, record.Stat, r.dir) || !opened(p, record.Stat, r.dir+"/gone") {
		t.Errorf("the watched paths are missing: %+v", p.Files)
	}
}

func TestStartedProgramThatWasWritten(t *testing.T) {
	r := newRun(t)
	c := r.dir + "/copy"
	r.record([]string{"-name", "n"}, "/bin/sh", "-c", "cp /bin/true "+c+".tmp && mv "+c+".tmp "+c+" && "+c)
	if w := strings.Join(r.named("n").Warnings, "\n"); !strings.Contains(w, "written during the run") || !strings.Contains(w, c) {
		t.Errorf("warnings: %q", w)
	}
}

func TestTypesByName(t *testing.T) {
	r := newRun(t)
	r.record([]string{"-name", "n"}, r.armed("types"))
	r.noWarnings()
	p := r.one(r.named("n"), "types")
	want(t, "types", p.Types, "map[main.thing]main.thing", "[4]main.thing")
}

// TestRestarts: a server per test, fifty times under one recorder.
func TestRestarts(t *testing.T) {
	r := newRun(t)
	srv := r.armed("srv")
	r.record(nil, r.armed("restarts"), srv)
	r.noWarnings()
	if len(r.recs) != 51 {
		t.Fatalf("%d records\n%s", len(r.recs), r.out)
	}
	for i, rec := range r.recs[:50] {
		p := r.one(rec, "srv")
		want(t, rec.Name, p.Hit, "main.main", "main.serve")
		if !p.Ended || p.Born != i || len(rec.Procs) != 2 {
			var all []string
			for _, o := range rec.Procs {
				all = append(all, fmt.Sprintf("%d %s %q born %d ended %v merged %d hit %d", o.ID, o.Exe, o.Args, o.Born, o.Ended, o.Merged, len(o.Hit)))
			}
			t.Errorf("record %d: ended %v, born %d, processes:\n%s", i, p.Ended, p.Born, strings.Join(all, "\n"))
		}
		d := r.one(rec, "restarts")
		if len(d.Conns) != 1 || !d.Conns[0].Recorded {
			t.Errorf("record %d: connections %+v", i, d.Conns)
		}
		if t.Failed() {
			return
		}
	}
	var rss10, fds10, rss50, fds50 int
	if _, err := fmt.Sscan(r.out[strings.Index(r.out, "recorder ")+9:], &rss10, &fds10, &rss50, &fds50); err != nil {
		t.Fatalf("%v: %s", err, r.out)
	}
	t.Logf("recorder after 10 restarts: %d kB, %d files; after 50: %d kB, %d files", rss10, fds10, rss50, fds50)
	if fds50 > fds10 || rss50 > rss10+20000 {
		t.Errorf("the recorder grows")
	}
}
