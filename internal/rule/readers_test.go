package rule

import (
	"slices"
	"testing"

	"testreach/internal/record"
	"testreach/internal/snap"
)

// secondTest adds TestB, a copy of TestA that uses only the given file. It notices a change, so
// that the row on files nobody read has nothing left to say.
func secondTest(w *world, f record.File) {
	for _, i := range []int{1, 3} {
		b := *w.recs[i]
		b.Name, b.Seq = "TestB", 2
		p := b.Procs[0]
		p.Files = []record.File{f}
		b.Procs = []record.Proc{p}
		w.recs = append(w.recs, &b)
	}
}

func use(op record.Op, rel string) record.File {
	return record.File{Op: op, Path: file(rel), Real: file(rel)}
}

// Each test must be judged by what it could have seen itself. That another test noticed the
// change does not help it.
func TestNoticedByAnotherTestOnly(t *testing.T) {
	flipped := snap.Entry{Type: "file", Size: 1, Hash: "a", Exec: true}
	for _, c := range []struct {
		name  string
		uses  record.File
		entry snap.Entry
		want  bool
	}{
		{"it opened a file and may have asked for its executable bit", open("data/a.txt", "a"), flipped, true},
		{"it listed a folder and saw that a file is a link now", use(record.List, "data"), snap.Entry{Type: "link", Target: "b.txt"}, true},
		{"it listed a folder and cannot see an executable bit", use(record.List, "data"), flipped, false},
		{"it read where a link leads and cannot see one either", use(record.Readlink, "data/a.txt"), flipped, false},
	} {
		w := newWorld()
		w.reads(c.uses)
		secondTest(w, use(record.Stat, "data/a.txt"))
		w.entry("data/a.txt", c.entry)
		p := w.decide(t)
		if p.Tests[0].Run != c.want || !p.Tests[1].Run {
			t.Errorf("%s: %+v, want TestA to run: %v", c.name, p.Tests, c.want)
		}
	}
}

// The source tree lists its own top folder as ".", and its files without a folder.
func TestListedTopFolder(t *testing.T) {
	w := newWorld()
	w.reads(record.File{Op: record.List, Path: root, Real: root})
	secondTest(w, use(record.Stat, "server.go"))
	w.entry("server.go", snap.Entry{Type: "link", Target: "other.go"})
	if p := w.decide(t); !p.Tests[0].Run {
		t.Errorf("a file in the listed top folder is a link now: %+v", p.Tests)
	}
}

// A program that hashes itself can be excused. A script that hashes it is another matter.
func TestWhoReadTheProgram(t *testing.T) {
	const itself, other = "the program " + server + ", read as a file by itself", "the program " + server + ", read as a file by another program"
	for _, c := range []struct {
		name    string
		program string // of the reader
		ignore  string
		want    []Reason
	}{
		{"itself", "s", "", []Reason{{RowFile, itself}}},
		{"a script", "", "", []Reason{{RowFile, other}}},
		{"itself, excused", "s", itself, nil},
		{"a script, although the program itself is excused", "", itself, []Reason{{RowFile, other}}},
	} {
		w := newWorld()
		for _, i := range []int{1, 3} {
			w.recs[i].Procs = append(w.recs[i].Procs, record.Proc{ID: 7, Program: c.program, Exe: "/usr/bin/x", Born: 1, Ended: true,
				Files: []record.File{{Op: record.Open, Path: "/bin/server", Real: "/bin/server"}}})
		}
		if c.ignore != "" {
			w.cfg.Ignore = []Exception{{Row: RowFile, What: c.ignore, Why: "test"}}
		}
		w.replace(fn("shop.never", "2"))
		if p := w.decide(t); !slices.Equal(p.Tests[0].Reasons, c.want) {
			t.Errorf("read by %s: %v, want %v", c.name, p.Tests[0].Reasons, c.want)
		}
	}
}

// The recorder gives a function as the program calls it. Assembly has an ending there, .abi0.
func TestLineOfAssembly(t *testing.T) {
	w := newWorld()
	const name = "shop.asm.abi0"
	for _, v := range []*snap.Snapshot{w.old, w.new} {
		v.Programs[server].Symbols[name] = append(v.Programs[server].Symbols[name], fn(name, "1"))
	}
	for _, p := range w.procs() {
		p.Lines = []string{name}
	}
	moved := fn(name, "1")
	moved.Line, moved.LineNV = hash("moved"), hash("moved")
	w.replace(moved)
	if p := w.decide(t); !slices.Equal(p.Tests[0].Reasons, []Reason{{RowLine, "shop.asm"}}) {
		t.Errorf("its line was looked up and it moved: %v", p.Tests[0].Reasons)
	}
}
