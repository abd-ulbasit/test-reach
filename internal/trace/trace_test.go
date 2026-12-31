//go:build linux

package trace_test

import (
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"testreach/internal/record"
	"testreach/internal/trace"
)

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
	original, err := os.ReadFile(filepath.Join(env(t, "REACH_TD"), "straight"))
	if err != nil || prog.SHA256 != sum(string(original)) || prog.Main != "td/straight" || p.ExeSHA != prog.SHA256 {
		t.Errorf("program: %+v exesha %s, the original has %s (%v)", prog, p.ExeSHA, sum(string(original)), err)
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

func sum(s string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(s))) }

// The rule trusts a recording only if it knows which source the test saw.
func TestSourceVersion(t *testing.T) {
	tree, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	git := func(args ...string) string {
		args = append([]string{"-C", tree, "-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)
		out, err := exec.Command("git", args...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %q: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q")
	git("commit", "-q", "--allow-empty", "-m", "one")
	commit := git("rev-parse", "HEAD")
	below := filepath.Join(tree, "a", "b")
	if err := os.MkdirAll(below, 0o755); err != nil {
		t.Fatal(err)
	}
	see := func(wantRoot, wantCommit string, flags ...string) {
		t.Helper()
		r := newRun(t)
		r.record(append(flags, "-name", "n"), r.armed("straight"))
		if got := r.named("n"); got.Root != wantRoot || got.Commit != wantCommit {
			t.Errorf("flags %q: source %q at %q, want %q at %q", flags, got.Root, got.Commit, wantRoot, wantCommit)
		}
	}
	see("", "")
	see(tree, commit, "-C", below)
	if err := os.WriteFile(filepath.Join(below, "new"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	see(tree, commit+record.Edited, "-C", tree)
}

// The rule compares what the recording began with, so our own variable must not be in it, and no
// value may be readable.
func TestStartEnvironment(t *testing.T) {
	t.Setenv("REACH_SECRET", "hunter2")
	r := newRun(t)
	r.record([]string{"-name", "n"}, r.armed("straight"))
	got := r.named("n").Env
	if got["REACH_SECRET"] != sum("hunter2") || got["PATH"] != sum(os.Getenv("PATH")) {
		t.Errorf("start environment: %v", got)
	}
	if _, ok := got[trace.SockEnv]; ok {
		t.Errorf("the recorder's own variable %s is in the start environment", trace.SockEnv)
	}
}

// TestTemporaryFolderBelongsToTheTests: the folder that TMPDIR names is not there when the
// recording begins, and the command makes and empties it between two marks.
func TestTemporaryFolderBelongsToTheTests(t *testing.T) {
	r := newRun(t)
	dir := filepath.Join(t.TempDir(), "later")
	t.Setenv("TMPDIR", dir)
	bin := os.Getenv("REACH_BIN")
	r.record(nil, "/bin/sh", "-c", "mkdir "+dir+" && "+bin+" mark one && rm -rf "+dir+" && mkdir "+dir+" && "+bin+" mark two")
	r.named("one")
	r.named("two")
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

// The runtime interrupts a function without calls by making it look as if it had called
// asyncPreempt. For a moment only a register, or a word on the stack that follows no call, says
// where it was.
func TestInterruptedAnywhere(t *testing.T) {
	r := newRun(t)
	r.record(nil, r.armed("preempt"))
	r.noWarnings()
	for _, rec := range r.recs[1:201] {
		want(t, rec.Name+" live", r.one(rec, "preempt").Live, "main.leaf0", "main.leaf1", "main.leaf2")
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
	if f, ok := find(record.Open, d+"/new"); ok && (!f.Made || f.SHA256 != "") {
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
