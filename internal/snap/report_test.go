package snap

// The comparison, the tree and the build settings, without compiling anything.

import (
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"testreach/internal/objects"
)

func TestReportTree(t *testing.T) {
	base := Entry{Type: "file", Exec: false, Size: 1, Hash: "h", Target: "t", Names: []string{"a"}}
	for field, change := range map[string]func(*Entry){
		"type":       func(e *Entry) { e.Type = "link" },
		"executable": func(e *Entry) { e.Exec = true },
		"size":       func(e *Entry) { e.Size = 2 },
		"hash":       func(e *Entry) { e.Hash = "i" },
		"target":     func(e *Entry) { e.Target = "u" },
		"names":      func(e *Entry) { e.Names = []string{"b"} },
	} {
		changed := base
		change(&changed)
		old := &Snapshot{Tree: map[string]Entry{"x": base, "gone": base, "same": base}}
		new := &Snapshot{Tree: map[string]Entry{"x": changed, "came": base, "same": base}}
		if got := Compare(old, new).Tree; !slices.Equal(got, []string{"came", "gone", "x"}) {
			t.Errorf("%s: %v", field, got)
		}
	}
}

func TestReportRows(t *testing.T) {
	p := &objects.Program{}
	old := &Snapshot{Commit: "1", Tool: "a", Env: map[string]string{"E": "1"}, Build: map[string]string{"B": "1"}, Programs: map[string]*objects.Program{"both": p, "was": p}}
	new := &Snapshot{Commit: "2", Tool: "b", Env: map[string]string{"E": "2"}, Build: map[string]string{"B": "2"}, Programs: map[string]*objects.Program{"both": p, "is": p}}
	r := Compare(old, new)
	if !r.Tool || !slices.Equal(r.Env, []string{"E"}) || !slices.Equal(r.Build, []string{"B"}) {
		t.Errorf("tool %v, environment %v, build %v", r.Tool, r.Env, r.Build)
	}
	if r.OldCommit != "1" || r.NewCommit != "2" || !slices.Equal(r.OnlyOld, []string{"was"}) || !slices.Equal(r.OnlyNew, []string{"is"}) || r.Programs["both"] == nil || len(r.Programs) != 1 {
		t.Errorf("%+v", r)
	}
	if same := Compare(old, old); same.Tool || same.EnvWhole || len(same.Env)+len(same.Build)+len(same.Tree) > 0 {
		t.Errorf("one snapshot against itself: %+v", same)
	}
}

func TestExecutableBit(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "run.sh")
	write(t, script, "x\n")
	out, err := exec.Command("git", "-C", dir, "init", "-q").CombinedOutput()
	must(t, wrap(err, out))
	tk := &taker{dir: dir, root: dir, env: os.Environ(), files: map[string]bool{}}
	for _, want := range []bool{false, true} {
		if want {
			must(t, os.Chmod(script, 0o755))
		}
		tree, err := tk.tree()
		must(t, err)
		if tree["run.sh"].Exec != want {
			t.Errorf("executable %v, the tree says %v", want, tree["run.sh"].Exec)
		}
		if tree["."].Exec || tree["."].Type != "dir" {
			t.Errorf("root: %+v", tree["."])
		}
	}
}

func TestBuildSettings(t *testing.T) {
	t.Parallel()
	dir := newProject(t).dir
	build := func(env ...string) map[string]string {
		tk := &taker{dir: dir, env: append(os.Environ(), env...)}
		s := &Snapshot{}
		must(t, tk.build(s))
		return s.Build
	}
	a := build("GOARCH=amd64", "GOAMD64=v1", "GOEXPERIMENT=")
	b := build("GOARCH=amd64", "GOAMD64=v3", "GOEXPERIMENT=fieldtrack")
	for _, name := range []string{"GOAMD64", "GOEXPERIMENT"} {
		if a[name] == b[name] {
			t.Errorf("%s: %q twice", name, a[name])
		}
	}
}

func TestValuesOfTheEnvironment(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	a := p.take(Options{Env: []string{"A=1", "B="}, Facts: []string{"cluster=1"}})
	b := p.take(Options{Env: []string{"A=2", "B="}, Facts: []string{"cluster=2"}})
	r := Compare(a, b)
	if !slices.Equal(r.Env, []string{"A"}) || !slices.Equal(r.Build, []string{"cluster"}) {
		t.Errorf("environment %v, build %v", r.Env, r.Build)
	}
	if a.Env["A"] == "1" || len(a.Env["A"]) != 64 {
		t.Errorf("the value is stored as %q", a.Env["A"])
	}
}

func TestModuleLine(t *testing.T) {
	m := &listModule{Path: "a", Version: "v1", Sum: "s"}
	plain := moduleLine(m)
	seen := map[string]bool{plain: true}
	for _, r := range []listModule{{Path: "b", Version: "v1", Sum: "t"}, {Path: "c", Version: "v1", Sum: "t"}, {Path: "b", Version: "v2", Sum: "t"}, {Path: "b", Version: "v1", Sum: "u"}} {
		m.Replace = &r
		line := moduleLine(m)
		if seen[line] {
			t.Errorf("replaced by %+v gives a line seen before: %q", r, line)
		}
		seen[line] = true
	}
}

// Every row of a report is printed, and a long list says how much it left out.
func TestReportPrint(t *testing.T) {
	r := &Report{Tool: true, EnvWhole: true, Build: []string{"b1"}, Env: []string{"e1"}, Tree: []string{"t1", "t2", "t3"}, OnlyOld: []string{"o1"}, OnlyNew: []string{"n1"},
		Programs: map[string]*objects.Diff{
			"quiet": {},
			"loud": {InitOrder: true, GoDebug: true, GoVersion: true, Modules: true, LinkVars: []string{"v1"}, Unexplained: []string{"u1"},
				Changed: []objects.Change{{Name: "c1", Kind: objects.Func, How: objects.Code}}},
		}}
	var b strings.Builder
	r.Print(&b, 2)
	for _, want := range []string{"reach itself", "b1", "e1", "whole environment", "3: t1, t2 ... and 1 more", "o1", "n1", "start-up order differs", "GODEBUG differs", "Go version differs", "module list differs", "v1", "u1", "func code", "c1", "program quiet\n  no difference"} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("no %q in:\n%s", want, b.String())
		}
	}
	if strings.Contains(b.String(), "t3") || strings.Count(b.String(), "no difference") != 1 {
		t.Errorf("printed:\n%s", b.String())
	}
}

// One difference of any kind is enough for a program not to be called unchanged.
func TestReportPrintOneDifference(t *testing.T) {
	for name, d := range map[string]*objects.Diff{
		"symbol": {Changed: []objects.Change{{}}}, "-X": {LinkVars: []string{"v"}}, "unexplained": {Unexplained: []string{"u"}},
		"order": {InitOrder: true}, "godebug": {GoDebug: true}, "version": {GoVersion: true}, "modules": {Modules: true},
	} {
		var b strings.Builder
		(&Report{OldCommit: "aaa", NewCommit: "bbb", Build: []string{"x", "y"}, Programs: map[string]*objects.Diff{"p": d}}).Print(&b, 2)
		if got := b.String(); strings.Contains(got, "no difference") || strings.Contains(got, "more") || !strings.HasPrefix(got, "old aaa\nnew bbb\n") {
			t.Errorf("%s:\n%s", name, got)
		}
	}
}

// What git lists and what is on disk can differ; links are never followed.
func TestTreeListing(t *testing.T) {
	dir, outside := t.TempDir(), t.TempDir()
	run := func(dir string, args ...string) {
		out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
		must(t, wrap(err, out))
	}
	write(t, filepath.Join(outside, "secret"), "x\n")
	run(outside, "init", "-q")
	run(dir, "init", "-q")
	write(t, filepath.Join(dir, "deleted"), "x\n")
	run(dir, "add", "deleted")
	must(t, os.Remove(filepath.Join(dir, "deleted")))
	write(t, filepath.Join(dir, "nested", "inner"), "x\n")
	run(filepath.Join(dir, "nested"), "init", "-q")
	write(t, filepath.Join(dir, "z"), "x\n")
	must(t, os.Symlink(outside, filepath.Join(dir, "link")))
	tk := &taker{dir: dir, root: dir, env: os.Environ(), files: map[string]bool{}}
	tree, err := tk.tree()
	must(t, err)
	got := slices.Sorted(maps.Keys(tree))
	if !slices.Equal(got, []string{".", "link", "nested", "nested/inner", "z"}) {
		t.Errorf("tree: %v", got)
	}
	if e := tree["link"]; e.Type != "link" || e.Exec || e.Target != outside {
		t.Errorf("a link: %+v", e)
	}
}

// A folder is what it holds. Its own time says nothing, and it changes when a file of the
// tree did not.
func TestTreeWrittenTimes(t *testing.T) {
	dir := t.TempDir()
	out, err := exec.Command("git", "-C", dir, "init", "-q").CombinedOutput()
	must(t, wrap(err, out))
	write(t, filepath.Join(dir, "sub", "f"), "x\n")
	tk := &taker{dir: dir, root: dir, env: os.Environ(), files: map[string]bool{}}
	before, err := tk.reading()
	must(t, err)
	must(t, os.Chtimes(filepath.Join(dir, "sub"), later, later))
	after, err := tk.reading()
	must(t, err)
	if path := before.changed(after); path != "" {
		t.Error("changed:", path)
	}
}
