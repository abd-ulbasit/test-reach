package rule

import (
	"fmt"

	"testreach/internal/record"
)

// touched is all that one test used, from all its recordings together.
type touched struct {
	name    string
	runs    int
	millis  int64
	funcs   map[string]map[string]bool // program (main package path) -> function
	lines   map[string]map[string]bool
	types   map[string]map[string]bool // program -> names of types it looked up while running
	noTrap  map[string]map[string]bool // functions the recorder could not watch: they count as entered
	builds  map[string]map[string]bool // program -> SHA-256 of the recorded build
	asFile  map[programRead]struct{}   // programs that were read as a file, not only started
	sources map[source]struct{}        // the versions of the source that its recordings saw
	files   map[fileUse]struct{}
	env     map[string]struct{} // variables it asked for, "*" for all of them
	ignored map[string]struct{} // folders that the recorder left out
	starts  []map[string]string // what each recording began with, see record.Record.Env
	conns   map[record.Conn]struct{}
	doubts  []Reason // reasons to run that need no comparison
}

// fileUse is a File without the parts that may differ from one recording to the next.
type fileUse struct {
	op         record.Op
	path, real string
	via        string // for a link on the way: the path that was asked for
	missing    bool
	made       bool
	sha        string
}

// programRead is a program under test that somebody read as a file.
type programRead struct {
	main   string
	itself bool // by the program itself
}

// source is the version of the source tree that a recording saw.
type source struct{ commit, root string }

func newTouched(name string) *touched {
	return &touched{
		name: name, funcs: map[string]map[string]bool{}, lines: map[string]map[string]bool{}, types: map[string]map[string]bool{}, noTrap: map[string]map[string]bool{}, builds: map[string]map[string]bool{},
		asFile: map[programRead]struct{}{}, sources: map[source]struct{}{}, files: map[fileUse]struct{}{}, env: map[string]struct{}{}, ignored: map[string]struct{}{}, conns: map[record.Conn]struct{}{},
	}
}

// onTheWay is a link that was followed to reach something else.
const onTheWay record.Op = "link on the way"

// addFile keeps links apart: a link is an input of its own. reader is the program that used the
// file, "" if it is none under test.
func (t *touched) addFile(f record.File, reader string, programs mains) {
	for _, l := range f.Links {
		t.files[fileUse{op: onTheWay, path: l.Path, real: l.Path, via: f.Path, made: l.Made}] = struct{}{}
	}
	if list := programs[f.Real]; len(list) > 0 {
		for main := range list {
			if f.Op != record.Exec && f.Op != record.Stat {
				t.asFile[programRead{main, reader == main}] = struct{}{}
			}
		}
		return
	}
	if f.Op != record.Write {
		t.files[fileUse{op: f.Op, path: f.Path, real: f.Real, missing: f.Missing, made: f.Made, sha: f.SHA256}] = struct{}{}
	}
}

// mains tells for the path of a recorded program which one it is. It holds the programs of all
// records together: a test may read a program that only another test starts.
type mains map[string]map[string]struct{}

func mainsOf(recs []*record.Record) mains {
	out := mains{}
	for _, r := range recs {
		for _, p := range r.Programs {
			if out[p.Path] == nil {
				out[p.Path] = map[string]struct{}{}
			}
			out[p.Path][p.Main] = struct{}{}
		}
	}
	return out
}

func (t *touched) doubt(row Row, format string, args ...any) {
	t.doubts = append(t.doubts, Reason{row, fmt.Sprintf(format, args...)})
}

func (t *touched) addProc(rec *record.Record, p *record.Proc, programs mains) {
	if p.Program != "" {
		prog := rec.Programs[p.Program]
		main := prog.Main // one without a name is in no snapshot, so its users run
		addAll(t.builds, main, []string{prog.SHA256})
		addAll(t.noTrap, main, prog.NoTrap)
		addAll(t.funcs, main, p.Hit, p.Live)
		addAll(t.lines, main, p.Lines)
		addAll(t.types, main, p.Types)
	} else {
		t.env["*"] = struct{}{} // nobody watched what a program that is not Go asked for
	}
	for _, f := range p.Files {
		t.addFile(f, rec.Programs[p.Program].Main, programs)
	}
	for _, e := range p.Env {
		t.env[e.Name] = struct{}{}
	}
	for _, c := range p.Conns {
		t.conns[c] = struct{}{}
	}
}

func addAll(m map[string]map[string]bool, key string, lists ...[]string) {
	if m[key] == nil {
		m[key] = map[string]bool{}
	}
	for _, l := range lists {
		for _, x := range l {
			m[key][x] = true
		}
	}
}

// run is one run of the recorder, in order.
type run struct {
	programs mains
	bySeq    map[int]*record.Record
	setup    []*record.Record
	tests    []*record.Record
}

func groupRuns(recs []*record.Record) (map[string]*run, error) {
	runs, programs := map[string]*run{}, mainsOf(recs)
	for _, r := range recs {
		g := runs[r.Run]
		if g == nil {
			g = &run{programs: programs, bySeq: map[int]*record.Record{}}
			runs[r.Run] = g
		}
		if old := g.bySeq[r.Seq]; old != nil {
			return nil, fmt.Errorf("recordings: run %s has two records number %d (%q and %q)", r.Run, r.Seq, old.Name, r.Name)
		}
		g.bySeq[r.Seq] = r
		if r.Setup {
			g.setup = append(g.setup, r)
		} else {
			g.tests = append(g.tests, r)
		}
	}
	return runs, nil
}

// collect puts together what each test used: its own record, the set-up, and the start of every
// process that was already running. With carry, also everything those processes did since then.
func collect(recs []*record.Record, carry bool) ([]*touched, error) {
	runs, err := groupRuns(recs)
	if err != nil {
		return nil, err
	}
	byName := map[string]*touched{}
	for _, id := range keysOf(runs) {
		g := runs[id]
		for _, r := range g.tests {
			t := byName[r.Name]
			if t == nil {
				t = newTouched(r.Name)
				byName[r.Name] = t
			}
			t.addRecord(g, r, carry)
		}
	}
	out := make([]*touched, 0, len(byName))
	for _, name := range keysOf(byName) {
		t := byName[name]
		t.millis /= int64(t.runs)
		out = append(out, t)
	}
	return out, nil
}

func (t *touched) addRecord(g *run, r *record.Record, carry bool) {
	t.runs++
	t.millis += r.Millis
	t.starts = append(t.starts, r.Env)
	t.sources[source{r.Commit, r.Root}] = struct{}{}
	for _, folder := range r.Ignored {
		t.ignored[folder] = struct{}{}
	}
	if r.Status != record.Pass {
		t.doubt(RowLastResult, "it ended with %q when recorded", r.Status)
	}
	for _, s := range append([]*record.Record{r}, g.setup...) {
		for _, w := range s.Warnings {
			t.doubt(RowWarning, "%s", w)
		}
		for i := range s.Procs {
			t.addProc(s, &s.Procs[i], g.programs)
		}
	}
	for i := range r.Procs {
		if p := &r.Procs[i]; p.Born < r.Seq {
			t.addPast(g, r, p, carry)
			t.addParents(g, p)
		}
	}
}

// addParents adds what the processes did that a running one came from, until it was there: it
// may go on with a file, a variable or a setting that only they read.
func (t *touched) addParents(g *run, p *record.Proc) {
	for p.Parent != 0 {
		parent := procByID(g.bySeq[p.Born], p.Parent)
		if parent == nil {
			t.doubt(RowUnknown, "process %d, from which process %d (%s) came, is missing in record %d", p.Parent, p.ID, p.Exe, p.Born)
			return
		}
		t.addSpan(g, parent, p.Born)
		p = parent
	}
}

// addPast adds what a process did before this test began.
func (t *touched) addPast(g *run, r *record.Record, p *record.Proc, carry bool) {
	last := p.Born
	if carry {
		last = r.Seq - 1
	}
	t.addSpan(g, p, last)
}

// addSpan adds what a process did from its start to the end of one record.
func (t *touched) addSpan(g *run, p *record.Proc, last int) {
	for seq := p.Born; seq <= last; seq++ {
		past := g.bySeq[seq]
		q := procByID(past, p.ID)
		if q == nil {
			t.doubt(RowUnknown, "record %d, where process %d (%s) was running, is missing", seq, p.ID, p.Exe)
			return
		}
		t.addProc(past, q, g.programs)
		for _, w := range past.Warnings {
			t.doubt(RowWarning, "%s", w)
		}
	}
}

func procByID(r *record.Record, id int) *record.Proc {
	if r == nil {
		return nil
	}
	for i := range r.Procs {
		if r.Procs[i].ID == id {
			return &r.Procs[i]
		}
	}
	return nil
}
