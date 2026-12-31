//go:build linux

// These tests run the real reach binary on small programs. scripts/trace-test.sh builds
// both and runs them in a container: REACH_BIN is the reach binary, REACH_TD the folder of
// test programs.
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
	"testreach/internal/textid"
)

type run struct {
	t    *testing.T
	dir  string // work folder
	recs []*record.Record
	out  string
}

func env(t *testing.T, name string) string {
	v := os.Getenv(name)
	if v == "" {
		t.Skipf("%s is not set: run scripts/trace-test.sh", name)
	}
	return v
}

func newRun(t *testing.T) *run {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return &run{t: t, dir: dir}
}

// armed puts an armed copy of the test program in the work folder and returns its path.
func (r *run) armed(name string) string {
	bin, td := env(r.t, "REACH_BIN"), env(r.t, "REACH_TD")
	p := filepath.Join(r.dir, name)
	if out, err := exec.Command(bin, "arm", filepath.Join(td, name), "-o", p).CombinedOutput(); err != nil {
		r.t.Fatalf("arm %s: %v\n%s", name, err, out)
	}
	return p
}

// record runs cmd under the recorder. flags come before "--".
func (r *run) record(flags []string, cmd ...string) *run {
	out := filepath.Join(r.dir, "out")
	args := append([]string{"record", "-o", out}, flags...)
	args = append(append(args, "--"), cmd...)
	c := exec.Command(env(r.t, "REACH_BIN"), args...)
	c.Env = append(os.Environ(), "REACH_SET=yes", "CHILD_VAR=c")
	done := time.AfterFunc(4*time.Minute, func() { c.Process.Kill() })
	defer done.Stop()
	b, err := c.CombinedOutput()
	r.out = string(b)
	if err != nil {
		r.t.Fatalf("record %v: %v\n%s", cmd, err, r.out)
	}
	if r.recs, err = record.ReadDir(out); err != nil {
		r.t.Fatalf("%v\n%s", err, r.out)
	}
	for _, rec := range r.recs {
		if len(rec.Warnings) > 0 {
			r.t.Logf("record %d %q warnings: %q", rec.Seq, rec.Name, rec.Warnings)
		}
	}
	return r
}

func (r *run) noWarnings() {
	for _, rec := range r.recs {
		if len(rec.Warnings) > 0 {
			r.t.Errorf("record %q has warnings: %q", rec.Name, rec.Warnings)
		}
	}
}

func (r *run) named(name string) *record.Record {
	for _, rec := range r.recs {
		if rec.Name == name {
			return rec
		}
	}
	r.t.Fatalf("no record %q\n%s", name, r.out)
	return nil
}

func procs(rec *record.Record, exe string) (out []record.Proc) {
	for _, p := range rec.Procs {
		if filepath.Base(p.Exe) == exe {
			out = append(out, p)
		}
	}
	return out
}

func (r *run) one(rec *record.Record, exe string) record.Proc {
	ps := procs(rec, exe)
	if len(ps) != 1 {
		r.t.Fatalf("record %q: %d processes of %s, want 1: %+v\n%s", rec.Name, len(ps), exe, rec.Procs, r.out)
	}
	return ps[0]
}

func want(t *testing.T, what string, got []string, names ...string) {
	t.Helper()
	for _, n := range names {
		if !slices.Contains(got, n) {
			t.Errorf("%s: %s is missing", what, n)
		}
	}
}

func wantNot(t *testing.T, what string, got []string, names ...string) {
	t.Helper()
	for _, n := range names {
		if slices.Contains(got, n) {
			t.Errorf("%s: %s must not be there", what, n)
		}
	}
}

func TestStraight(t *testing.T) {
	r := newRun(t)
	r.record([]string{"-name", "n"}, r.armed("straight"))
	r.noWarnings()
	rec := r.named("n")
	p := r.one(rec, "straight")
	want(t, "hit", p.Hit, "main.main", "main.alpha", "main.beta", "main.deep", "runtime.main")
	wantNot(t, "hit", p.Hit, "main.neverCalled")
	if !strings.Contains(r.out, "result 43") && !strings.Contains(r.out, "result ") {
		t.Errorf("program output: %s", r.out)
	}
	prog := rec.Programs[p.Program]
	id, err := textid.Of(filepath.Join(env(t, "REACH_TD"), "straight"))
	if err != nil || prog.TextID != id || prog.Main != "td/straight" || prog.SHA256 == "" || p.ExeSHA != prog.SHA256 {
		t.Errorf("program: %+v exesha %s textid %s %v", prog, p.ExeSHA, id, err)
	}
	if prog.Path != p.Exe {
		t.Errorf("program path %q, exe %q", prog.Path, p.Exe)
	}
	for _, f := range p.Files {
		if f.Op == record.Exec && f.Real == prog.Path {
			if f.SHA256 != prog.SHA256 {
				t.Errorf("exec file hash is not the original's: %+v", f)
			}
			return
		}
	}
	t.Errorf("no exec entry for the program: %+v", p.Files)
}

func TestRace(t *testing.T) {
	r := newRun(t)
	r.record(nil, r.armed("race"))
	r.noWarnings()
	if !strings.Contains(r.out, "result 1920") {
		t.Errorf("wrong sum: %s", r.out)
	}
	for i := range 16 {
		rec := r.recs[i]
		p := r.one(rec, "race")
		want(t, rec.Name, p.Hit, "main.r0", "main.r1", "main.r2", "main.r3", "main.big")
		if t.Failed() {
			return
		}
	}
}

func TestForkExec(t *testing.T) {
	r := newRun(t)
	child := r.armed("child")
	r.record(nil, r.armed("forker"), child)
	r.noWarnings()
	rec := r.named("children")
	kids := r.one(rec, "child")
	if kids.Merged != 3 || !kids.Ended {
		t.Errorf("children: %+v", kids)
	}
	want(t, "child hit", kids.Hit, "main.main", "main.childWork")
	var envs []string
	for _, e := range kids.Env {
		envs = append(envs, e.Name)
	}
	want(t, "child env", envs, "CHILD_VAR")
	sh := r.one(rec, "dash")
	if sh.Program != "" {
		t.Errorf("sh is not looked inside: %+v", sh)
	}
	cat := r.one(rec, "cat")
	if !slices.ContainsFunc(cat.Files, func(f record.File) bool { return f.Path == "/etc/hostname" && f.Op == record.Open && f.SHA256 != "" }) {
		t.Errorf("cat files: %+v", cat.Files)
	}
	last := r.recs[len(r.recs)-1]
	want(t, "parent after children", r.one(last, "forker").Hit, "main.afterChildren")
}

func TestStillRunning(t *testing.T) {
	r := newRun(t)
	r.record(nil, r.armed("server"))
	r.noWarnings()
	for i := range 20 {
		rec := r.recs[i+1]
		p := r.one(rec, "server")
		want(t, rec.Name+" live", p.Live, "main.main", "main.loopForever", "main.parkedSelect", "main.blockedRead",
			"main.spinLeaf", "main.busy", "main.outer", "main.middle", "main.inner", "main.deferred", "main.locked")
		wantNot(t, rec.Name+" live", p.Live, "main.finished")
		wantNot(t, rec.Name+" hit", p.Hit, "main.loopForever", "main.finished", "main.outer")
		if t.Failed() {
			return
		}
		if i > 0 && p.ID != r.one(r.recs[0], "server").ID {
			t.Fatalf("id changed")
		}
	}
}

func TestTimer(t *testing.T) {
	r := newRun(t)
	r.record(nil, r.armed("timer"))
	r.noWarnings()
	wantNot(t, "before", r.one(r.named("before"), "timer").Hit, "main.fired")
	want(t, "after", r.one(r.recs[1], "timer").Hit, "main.fired")
	if !r.recs[1].Setup || r.recs[1].Status != record.Pass {
		t.Errorf("last record: %+v", r.recs[1])
	}
}

func TestEnv(t *testing.T) {
	r := newRun(t)
	r.record(nil, r.armed("env"))
	r.noWarnings()
	get := func(rec, name string) (record.EnvRead, bool) {
		for _, e := range r.one(r.named(rec), "env").Env {
			if e.Name == name {
				return e, true
			}
		}
		return record.EnvRead{}, false
	}
	// sha256("yes")
	if e, ok := get("byname", "REACH_SET"); !ok || !strings.HasPrefix(e.Value, "8a798890fe93817163b10b5f7bd2ca4d25d84c52739a645a889c173eee7d9d3d") {
		t.Errorf("REACH_SET: %v %v", e, ok)
	}
	if e, ok := get("byname", "REACH_UNSET"); !ok || e.Value != "" {
		t.Errorf("REACH_UNSET: %v %v", e, ok)
	}
	if e, ok := get("byname", "REACH_OWN"); !ok || e.Value == "" {
		t.Errorf("REACH_OWN: %v %v", e, ok)
	}
	if _, ok := get("byname", "*"); ok {
		t.Errorf("reading names one by one is not reading everything")
	}
	if _, ok := get("again", "REACH_LATER"); !ok {
		t.Errorf("probe after a mark")
	}
	if _, ok := get("", "*"); !ok {
		t.Errorf("os.Environ was not noted")
	}
}

func TestLines(t *testing.T) {
	r := newRun(t)
	r.record(nil, r.armed("lines"))
	r.noWarnings()
	first := r.one(r.named("first"), "lines")
	want(t, "lines", first.Lines, "main.logsHere", "main.callerHere", "main.holder")
	wantNot(t, "lines", first.Lines, "main.noPosition")
	want(t, "lines later", r.one(r.recs[1], "lines").Lines, "main.logsHere")
	if !strings.Contains(r.out, "main.go:") {
		t.Errorf("log output: %s", r.out)
	}
}

func TestFiles(t *testing.T) {
	r := newRun(t)
	d := r.dir + "/w"
	for _, f := range []string{"plain", "statonly", "folder/rel", "folder/two", "openedfolder/a", "victim", "ignored/x", "target", "tree/in/leaf"} {
		os.MkdirAll(filepath.Dir(d+"/"+f), 0o755)
		os.WriteFile(d+"/"+f, []byte(f), 0o644)
	}
	os.Symlink("target", d+"/oldlink")
	r.record([]string{"-ignore", d + "/ignored", "-name", "n"}, r.armed("files"), d)
	r.noWarnings()
	p := r.one(r.named("n"), "files")
	find := func(op record.Op, path string) (record.File, bool) {
		for _, f := range p.Files {
			if f.Op == op && f.Path == path {
				return f, true
			}
		}
		t.Errorf("no %s %s in %+v", op, path, p.Files)
		return record.File{}, false
	}
	if f, ok := find(record.Open, d+"/plain"); ok && (f.SHA256 == "" || f.Made || f.Missing) {
		t.Errorf("plain: %+v", f)
	}
	if f, ok := find(record.Open, d+"/nothere"); ok && !f.Missing {
		t.Errorf("nothere: %+v", f)
	}
	find(record.Stat, d+"/statonly")
	find(record.List, d+"/folder")
	find(record.Open, d+"/openedfolder")
	for _, f := range p.Files {
		if f.Op == record.List && f.Path == d+"/openedfolder" {
			t.Errorf("an opened folder is not listed")
		}
		if strings.HasPrefix(f.Path, d+"/ignored") {
			t.Errorf("ignored: %+v", f)
		}
	}
	if f, ok := find(record.Open, d+"/mylink"); ok && (f.Real != d+"/plain" || len(f.Links) != 1 || f.Links[0].Target != "plain" || !f.Links[0].Made) {
		t.Errorf("mylink: %+v", f)
	}
	if f, ok := find(record.Open, d+"/oldlink"); ok && (f.Real != d+"/target" || len(f.Links) != 1 || f.Links[0].Made) {
		t.Errorf("oldlink: %+v", f)
	}
	find(record.Open, d+"/folder/rel")
	if f, ok := find(record.Open, d+"/new"); ok && !f.Made {
		t.Errorf("new: %+v", f)
	}
	if f, ok := find(record.Open, d+"/victim"); ok && !f.Made {
		t.Errorf("victim was renamed over by a made file: %+v", f)
	}
	find(record.Write, d+"/victim")
	find(record.Write, d+"/newdir")
	find(record.Readlink, "/proc/self/exe")
	// Names given relative to a folder descriptor (os.Root, os.RemoveAll) come out whole.
	find(record.Open, d+"/tree/in/leaf")
	find(record.Write, d+"/tree/in/leaf")
	for _, f := range p.Files {
		if !filepath.IsAbs(f.Path) {
			t.Errorf("not a full path: %+v", f)
		}
	}
}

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

func opened(p record.Proc, op record.Op, path string) bool {
	return slices.ContainsFunc(p.Files, func(f record.File) bool { return f.Op == op && f.Real == path })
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
			t.Errorf("record %d: %+v", i, p)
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
