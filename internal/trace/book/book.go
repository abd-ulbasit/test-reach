// Package book keeps what has been seen since the last mark and turns it into one record.
//
// It exists apart from the tracing so that merging and resetting can be tested anywhere.
// If it dropped or mixed up an entry, a test would look as if it had used less than it did.
package book

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"testreach/internal/record"
)

type set map[string]bool

func (s set) sorted() []string {
	out := make([]string, 0, len(s))
	for k := range s {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

// Sum gives a file's hash when it is ready.
type Sum func() (string, error)

type file struct {
	f   record.File
	sum Sum
}

// Proc is one running process. Its methods may be called on a nil Proc, which records
// nothing: the recorder's own helpers are not part of the test.
type Proc struct {
	id            int
	parent        *Proc
	program       string
	exe, exeSHA   string
	args          []string
	born          int
	ended         bool
	sticky        set // warnings that stay as long as the process does
	hit, live, ln set
	types         set
	files         map[string]file
	env           map[record.EnvRead]bool
	conns         map[record.Conn]bool
}

// Book is the recording in progress.
type Book struct {
	run      string
	begin    Begin
	seq      int
	nextID   int
	procs    []*Proc
	programs map[string]record.Program
	progWarn map[string]set
	warnings set
}

// Begin is what is known before the command starts, see the fields of record.Record.
type Begin struct {
	Env          map[string]string
	Commit, Root string
	Ignored      []string
}

// New starts an empty book.
func New(run string, begin Begin) *Book {
	return &Book{run: run, begin: begin, programs: map[string]record.Program{}, progWarn: map[string]set{}, warnings: set{}}
}

// Seq is the number of the record being collected.
func (b *Book) Seq() int { return b.seq }

// Program names a program and returns its id. The same build at the same path is one.
func (b *Book) Program(p record.Program) string {
	for i := 1; i <= len(b.programs); i++ {
		id := fmt.Sprintf("p%d", i)
		if old := b.programs[id]; old.SHA256 == p.SHA256 && old.Path == p.Path {
			return id
		}
	}
	id := fmt.Sprintf("p%d", len(b.programs)+1)
	b.programs[id] = p
	return id
}

// ProgramWarn adds a warning to every record that uses the program.
func (b *Book) ProgramWarn(id, msg string) {
	if b.progWarn[id] == nil {
		b.progWarn[id] = set{}
	}
	b.progWarn[id][msg] = true
}

// Warn says that something could not be followed in this record.
func (b *Book) Warn(format string, a ...any) { b.warnings[fmt.Sprintf(format, a...)] = true }

// Start adds a process.
func (b *Book) Start(program, exe, exeSHA string, args []string) *Proc {
	b.nextID++
	p := &Proc{id: b.nextID, program: program, exe: exe, exeSHA: exeSHA, args: args, born: b.seq, sticky: set{}}
	p.reset()
	b.procs = append(b.procs, p)
	return p
}

func (p *Proc) reset() {
	p.hit, p.live, p.ln, p.types = set{}, set{}, set{}, set{}
	p.files, p.env = map[string]file{}, map[record.EnvRead]bool{}
	if p.conns == nil { // a connection may stay open and be used again without a call that shows it
		p.conns = map[record.Conn]bool{}
	}
}

// Fork adds a copy of a process: what ran in the parent may still be on the child's stack.
func (b *Book) Fork(parent *Proc) *Proc {
	c := b.Start(parent.program, parent.exe, parent.exeSHA, parent.args)
	for _, s := range []set{parent.hit, parent.live} {
		for n := range s {
			c.live[n] = true
		}
	}
	c.Inherit(parent)
	return c
}

// Inherit takes over what lasts of the process this one came from: warnings and connections.
func (p *Proc) Inherit(from *Proc) {
	if p == nil || from == nil {
		return
	}
	p.parent = from
	for c := range from.conns {
		p.conns[c] = true
	}
	for w := range from.sticky {
		p.sticky[w] = true
	}
}

// End marks the process as gone.
func (p *Proc) End() {
	if p != nil {
		p.ended = true
	}
}

// Stick adds a warning to this and every later record the process is in.
func (p *Proc) Stick(format string, a ...any) {
	if p != nil {
		p.sticky[fmt.Sprintf(format, a...)] = true
	}
}

func (p *Proc) add(to func(*Proc) set, names []string) {
	if p == nil {
		return
	}
	for _, n := range names {
		to(p)[n] = true
	}
}

// Hit notes functions that were entered.
func (p *Proc) Hit(names ...string) { p.add(func(p *Proc) set { return p.hit }, names) }

// Live notes functions that were running when this record began.
func (p *Proc) Live(names ...string) { p.add(func(p *Proc) set { return p.live }, names) }

// Line notes functions whose position was looked up.
func (p *Proc) Line(names ...string) { p.add(func(p *Proc) set { return p.ln }, names) }

// Type notes a type that was asked for by name.
func (p *Proc) Type(name string) { p.add(func(p *Proc) set { return p.types }, []string{name}) }

// File notes a path. sum may be nil.
func (p *Proc) File(f record.File, sum Sum) {
	if p == nil {
		return
	}
	key := fmt.Sprintf("%s\x00%s\x00%s\x00%v\x00%v\x00%v\x00%t", f.Path, f.Op, f.Real, f.Links, f.Missing, f.Made, sum != nil)
	if _, ok := p.files[key]; !ok || sum != nil {
		// The same path read twice may have held different content: keep both.
		if sum != nil {
			key += fmt.Sprintf("\x00%d", len(p.files))
		}
		p.files[key] = file{f, sum}
	}
}

// Env notes one question about the environment.
func (p *Proc) Env(e record.EnvRead) {
	if p != nil {
		p.env[e] = true
	}
}

// Conn notes an outgoing connection.
func (p *Proc) Conn(c record.Conn) {
	if p != nil {
		p.conns[c] = true
	}
}

// Cut ends the record being collected and begins the next one.
func (b *Book) Cut(name string, status record.Status, setup bool, millis int64) *record.Record {
	rec := &record.Record{Name: name, Status: status, Setup: setup, Seq: b.seq, Run: b.run, Millis: millis,
		Env: b.begin.Env, Commit: b.begin.Commit, Root: b.begin.Root, Ignored: b.begin.Ignored,
		Programs: map[string]record.Program{}}
	warn := set{}
	for w := range b.warnings {
		warn[w] = true
	}
	merged := map[string]int{}
	needed := b.ancestors()
	var alive []*Proc
	for _, p := range b.procs {
		for w := range p.sticky {
			warn[w] = true
		}
		if p.program != "" {
			rec.Programs[p.program] = b.programs[p.program]
			for w := range b.progWarn[p.program] {
				warn[w] = true
			}
		}
		out := p.out(warn)
		key := strings.Join([]string{p.program, p.exe, p.exeSHA}, "\x00")
		if p.ended && p.born == b.seq && !needed[p] {
			if i, ok := merged[key]; ok {
				union(&rec.Procs[i], out)
				continue
			}
			merged[key] = len(rec.Procs)
		}
		rec.Procs = append(rec.Procs, out)
		if !p.ended {
			alive = append(alive, p)
			p.reset()
		}
	}
	for i := range rec.Procs {
		tidy(&rec.Procs[i])
	}
	rec.Warnings = warn.sorted()
	b.procs, b.warnings = alive, set{}
	b.seq++
	return rec
}

// ancestors are the processes that living ones came from. They must be found by their number
// later, so they are not merged with others.
func (b *Book) ancestors() map[*Proc]bool {
	out := map[*Proc]bool{}
	for _, p := range b.procs {
		for q := p.parent; !p.ended && q != nil && !out[q]; q = q.parent {
			out[q] = true
		}
	}
	return out
}

func (p *Proc) out(warn set) record.Proc {
	out := record.Proc{ID: p.id, Program: p.program, Exe: p.exe, ExeSHA: p.exeSHA, Args: p.args, Born: p.born,
		Ended: p.ended, Merged: 1, Hit: p.hit.sorted(), Live: p.live.sorted(), Lines: p.ln.sorted(), Types: p.types.sorted()}
	if p.parent != nil {
		out.Parent = p.parent.id
	}
	for _, f := range p.files {
		if f.sum != nil {
			sum, err := f.sum()
			if err != nil {
				warn[err.Error()] = true
			}
			f.f.SHA256 = sum
		}
		out.Files = append(out.Files, f.f)
	}
	for e := range p.env {
		out.Env = append(out.Env, e)
	}
	for c := range p.conns {
		out.Conns = append(out.Conns, c)
	}
	return out
}

func union(to *record.Proc, from record.Proc) {
	to.Merged += from.Merged
	to.Parent = 0 // they had several, all within this record
	to.Hit = append(to.Hit, from.Hit...)
	to.Live = append(to.Live, from.Live...)
	to.Lines = append(to.Lines, from.Lines...)
	to.Types = append(to.Types, from.Types...)
	to.Files = append(to.Files, from.Files...)
	to.Env = append(to.Env, from.Env...)
	to.Conns = append(to.Conns, from.Conns...)
}

func tidy(p *record.Proc) {
	for _, l := range []*[]string{&p.Hit, &p.Live, &p.Lines, &p.Types} {
		slices.Sort(*l)
		*l = slices.Compact(*l)
	}
	fileKey := func(f record.File) string { return fmt.Sprintf("%s\x00%+v", f.Path, f) }
	sort.Slice(p.Files, func(i, j int) bool { return fileKey(p.Files[i]) < fileKey(p.Files[j]) })
	p.Files = slices.CompactFunc(p.Files, func(a, b record.File) bool { return fileKey(a) == fileKey(b) })
	sort.Slice(p.Env, func(i, j int) bool { return fmt.Sprint(p.Env[i]) < fmt.Sprint(p.Env[j]) })
	p.Env = slices.Compact(p.Env)
	sort.Slice(p.Conns, func(i, j int) bool { return fmt.Sprint(p.Conns[i]) < fmt.Sprint(p.Conns[j]) })
	p.Conns = slices.Compact(p.Conns)
}
