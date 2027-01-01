package book

import (
	"errors"
	"slices"
	"testing"

	"testreach/internal/record"
)

func conns(p record.Proc) (out []string) {
	for _, c := range p.Conns {
		out = append(out, c.Addr)
	}
	return out
}

// A connection may stay open over a mark and be used again with no call that shows it.
func TestConnectionsLastOverMarks(t *testing.T) {
	b := New("r", Begin{})
	p := b.Start("", "/x", "", nil)
	p.Conn(record.Conn{Addr: "a:1"})
	b.Cut("one", record.Pass, false, 0)
	if got := conns(b.Cut("two", record.Pass, false, 0).Procs[0]); !slices.Equal(got, []string{"a:1"}) {
		t.Errorf("after a mark: %q", got)
	}
}

// A new process, or a new program in the same one, has the open connections and the warnings of
// the one it came from, and in a fork what ran there may still be running.
func TestWhatIsTakenOverFromTheOneBefore(t *testing.T) {
	b := New("r", Begin{})
	old := b.Start("", "/x", "", nil)
	old.Conn(record.Conn{Addr: "a:1"})
	old.Stick("lost")
	old.Hit("f")
	b.Fork(old)
	next := b.Start("", "/y", "", nil)
	next.Inherit(old)
	b.Cut("one", record.Pass, false, 0)
	old.End()
	b.Cut("two", record.Pass, false, 0)
	rec := b.Cut("three", record.Pass, false, 0)
	if !slices.Equal(rec.Warnings, []string{"lost"}) {
		t.Errorf("warnings: %q", rec.Warnings)
	}
	for _, p := range rec.Procs {
		if got := conns(p); !slices.Equal(got, []string{"a:1"}) || p.Parent != old.id {
			t.Errorf("%s: connections %q, parent %d", p.Exe, got, p.Parent)
		}
	}
}

func TestForkedProcessHasWhatRanInTheParent(t *testing.T) {
	b := New("r", Begin{})
	old := b.Start("", "/x", "", nil)
	old.Hit("f")
	b.Fork(old)
	if got := b.Cut("one", record.Pass, false, 0).Procs[1].Live; !slices.Equal(got, []string{"f"}) {
		t.Errorf("live in the child: %q", got)
	}
}

// Short processes are merged, but not one that a living process came from, however far back:
// it must be found by its number.
func TestProcessesThatOthersCameFromAreNotMerged(t *testing.T) {
	b := New("r", Begin{})
	other := b.Start("", "/x", "", nil)
	grand := b.Start("", "/x", "", nil)
	parent := b.Fork(grand)
	child := b.Fork(parent)
	other.End()
	grand.End()
	parent.End()
	rec := b.Cut("one", record.Pass, false, 0)
	got := map[int]int{}
	for _, p := range rec.Procs {
		got[p.ID] = p.Parent
	}
	if got[child.id] != parent.id || got[parent.id] != grand.id {
		t.Errorf("number -> parent: %v", got)
	}
	if _, ok := got[grand.id]; !ok {
		t.Errorf("the first one is gone: %v", got)
	}
}

// One entry that stands for several processes has no one parent, and holds what each of them had.
func TestMergedProcesses(t *testing.T) {
	b := New("r", Begin{})
	a, c := b.Start("", "/x", "", nil), b.Start("", "/x", "", nil)
	root := b.Start("", "/root", "", nil)
	for _, name := range []string{"one", "two"} {
		p := b.Fork(root)
		p.exe = "/y"
		p.Env(record.EnvRead{Name: name})
		p.Conn(record.Conn{Addr: name})
		p.End()
	}
	a.End()
	c.End()
	rec := b.Cut("one", record.Pass, false, 0)
	i := slices.IndexFunc(rec.Procs, func(p record.Proc) bool { return p.Exe == "/y" })
	p := rec.Procs[i]
	if p.Merged != 2 || p.Parent != 0 {
		t.Errorf("merged %d, parent %d", p.Merged, p.Parent)
	}
	if len(p.Env) != 2 || len(p.Conns) != 2 {
		t.Errorf("environment %v, connections %v", p.Env, p.Conns)
	}
}

func TestAHashThatFailedIsAWarning(t *testing.T) {
	b := New("r", Begin{})
	p := b.Start("", "/x", "", nil)
	p.File(record.File{Op: record.Open, Path: "/f"}, func() (string, error) { return "", errors.New("no hash") })
	if got := b.Cut("one", record.Pass, false, 0).Warnings; !slices.Equal(got, []string{"no hash"}) {
		t.Errorf("warnings: %q", got)
	}
}

func TestIgnoredFoldersAreInEveryRecord(t *testing.T) {
	b := New("r", Begin{Ignored: []string{"/i"}})
	for _, name := range []string{"one", "two"} {
		if got := b.Cut(name, record.Pass, false, 0).Ignored; !slices.Equal(got, []string{"/i"}) {
			t.Errorf("%s: %q", name, got)
		}
	}
}
