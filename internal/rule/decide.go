package rule

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"

	"testreach/internal/record"
	"testreach/internal/snap"
)

// Input is one question: which of these recorded tests can the change from Old to New reach?
type Input struct {
	Old, New *snap.Snapshot
	Records  []*record.Record
	Config   *Config
	// Tests are the tests that exist now. One without a recording runs.
	Tests []string
	// Carry counts everything a server did since it started, not only its start (see the design,
	// known gaps).
	Carry bool
	// OtherBuild allows recordings of another build than Old. Studies over many commits use it
	// with one recording; a real decision must not.
	OtherBuild bool
	// Without switches one row off. Only the benchmark uses it, to show that the row matters.
	Without Row
	// Outside reads a file outside the source tree now: its SHA-256, or false if it is missing.
	Outside func(path string) (string, bool)
}

// decider holds what is worked out once per change.
type decider struct {
	in       *Input
	programs map[string]*programDiff
	noticed  map[string]bool // changed paths in the source tree of which some test saw what changed
	all      []Reason
	notes    []Difference
	hits     map[Difference]int // Row and What only
}

// Decide answers for every test. An error means no answer: then every test must run.
func Decide(in *Input) (*Plan, error) {
	if err := in.Config.check(); err != nil {
		return nil, err
	}
	tests, err := collect(in.Records, in.Carry)
	if err != nil {
		return nil, err
	}
	d := &decider{in: in, noticed: map[string]bool{}, hits: map[Difference]int{}}
	d.build()
	d.comparePrograms()
	d.compareTree(tests)
	d.all = d.keep(d.all)

	p := &Plan{Old: in.Old.Commit, New: in.New.Commit}
	for _, r := range d.all {
		p.Everything = append(p.Everything, fmt.Sprintf("%s: %s", r.Row, r.What))
	}
	have := map[string]bool{}
	for _, t := range tests {
		have[t.name] = true
		reasons := d.keep(append(append([]Reason{}, d.all...), d.reasons(t)...))
		for _, r := range reasons {
			d.hits[Difference{Row: r.Row, What: r.What}]++
		}
		p.Tests = append(p.Tests, Decision{Test: t.name, Run: len(reasons) > 0, Reasons: reasons, Millis: t.millis})
	}
	for _, name := range in.Tests {
		if !have[name] {
			r := d.keep([]Reason{{RowNew, "it was never recorded"}})
			p.Tests = append(p.Tests, Decision{Test: name, Run: len(r) > 0, Reasons: r})
		}
	}
	slices.SortFunc(p.Tests, func(a, b Decision) int { return strings.Compare(a.Test, b.Test) })
	d.together(p.Tests)
	p.Accounted = d.accounted()
	return p, nil
}

// together makes all tests run if one of them does, unless the settings say that no test sees
// what another one leaves behind. A chosen test must find what the skipped ones would have left,
// and a skipped one may break on what a chosen one leaves now.
func (d *decider) together(tests []Decision) {
	first := slices.IndexFunc(tests, func(t Decision) bool { return t.Run })
	if d.in.Config.Isolated != "" || first < 0 {
		return
	}
	r := Reason{RowShared, "it may share a server with " + tests[first].Test + ", which runs"}
	if d.dropped(r) {
		return
	}
	for i := range tests {
		if !tests[i].Run {
			tests[i].Run, tests[i].Reasons = true, []Reason{r}
			d.hits[Difference{Row: r.Row, What: r.What}]++
		}
	}
}

// reasons lists why one test must run, apart from what makes every test run.
func (d *decider) reasons(t *touched) []Reason {
	r := append([]Reason{}, t.doubts...)
	if t.runs < d.in.Config.MinRecordings {
		r = append(r, Reason{RowNew, fmt.Sprintf("recorded %d times, %d wanted", t.runs, d.in.Config.MinRecordings)})
	}
	r = append(r, d.sourceReasons(t)...)
	r = append(r, d.ignoredReasons(t)...)
	r = append(r, d.programReasons(t)...)
	r = append(r, d.selfReadReasons(t)...)
	r = append(r, d.fileReasons(t)...)
	r = append(r, d.envReasons(t)...)
	return append(r, d.connReasons(t)...)
}

// sourceReasons checks that the recording saw the source tree that the old snapshot describes. What
// a listing or a look at a file gave is not recorded, so only this ties them to a version.
func (d *decider) sourceReasons(t *touched) []Reason {
	var out []Reason
	for s := range t.sources {
		switch {
		case s.root != "" && s.root != d.in.Old.Root:
			out = append(out, Reason{RowUnknown, "it was recorded in the folder " + s.root + ", and the old snapshot describes " + d.in.Old.Root})
		case !d.in.OtherBuild && (s.root == "" || s.commit == "" || s.commit != d.in.Old.Commit || strings.HasSuffix(s.commit, record.Edited)):
			out = append(out, Reason{RowUnknown, fmt.Sprintf("it was recorded with the source at %q, and the old snapshot describes %q", s.commit, d.in.Old.Commit)})
		}
	}
	return out
}

// ignoredReasons is about folders that the recorder left out. Outside the source tree the settings
// may speak for them, inside it nobody can. Nobody can for a program under test either: it is
// another one in each version, and whether a test read it as a file is not in the recording.
func (d *decider) ignoredReasons(t *touched) []Reason {
	var out []Reason
	for folder := range t.ignored {
		_, inTree := d.relative(folder)
		if inTree || holds(folder, d.in.Old.Root) || d.in.Config.Outside == "" {
			out = append(out, Reason{RowUnknown, "the recorder was told to leave out " + folder})
		}
		for main := range d.within(folder) {
			if p := d.programs[main]; p == nil || p.differs {
				out = append(out, Reason{RowUnknown, "the recorder was told to leave out " + folder + ", which holds the program " + main})
			}
		}
	}
	return out
}

// within gives the recorded programs that lie below a folder.
func (d *decider) within(folder string) map[string]struct{} {
	out := map[string]struct{}{}
	for file, list := range mainsOf(d.in.Records) {
		if holds(folder, file) {
			maps.Copy(out, list)
		}
	}
	return out
}

// keep sorts, removes repeats and drops the reasons the user or the benchmark switched off.
func (d *decider) keep(in []Reason) []Reason {
	slices.SortFunc(in, func(a, b Reason) int { return cmp.Or(cmp.Compare(a.Row, b.Row), cmp.Compare(a.What, b.What)) })
	return slices.DeleteFunc(slices.Compact(in), d.dropped)
}

func (d *decider) dropped(r Reason) bool {
	if d.in.Without != "" && r.Row == d.in.Without {
		return true
	}
	for _, e := range d.in.Config.Ignore {
		if e.Row == r.Row && match(e.What, r.What) {
			return true
		}
	}
	return false
}

// everyone notes a difference that makes every test run.
func (d *decider) everyone(row Row, format string, args ...any) {
	d.all = append(d.all, Reason{row, fmt.Sprintf(format, args...)})
}

// note records a difference that is known to reach no test by itself, and why.
func (d *decider) note(row Row, what, why string) {
	d.notes = append(d.notes, Difference{Row: row, What: what, Why: why})
}

func (d *decider) accounted() []Difference {
	out := append([]Difference{}, d.notes...)
	for h, n := range d.hits {
		h.Tests = n
		out = append(out, h)
	}
	slices.SortFunc(out, func(a, b Difference) int {
		return cmp.Or(cmp.Compare(a.Row, b.Row), cmp.Compare(a.What, b.What), cmp.Compare(a.Why, b.Why))
	})
	return out
}

// build compares how the two versions were made.
func (d *decider) build() {
	o, n := d.in.Old, d.in.New
	if o.Version != n.Version || o.Tool != n.Tool {
		d.everyone(RowBuild, "the snapshots were made by different versions of reach or with different settings")
	}
	for _, k := range keysOf(o.Build, n.Build) {
		a, okA := o.Build[k]
		b, okB := n.Build[k]
		if a != b || okA != okB {
			d.everyone(RowBuild, "%s: %q became %q", k, a, b)
		}
	}
}

// keysOf gives every key of the maps once, in order.
func keysOf[V any](all ...map[string]V) []string {
	together := map[string]V{}
	for _, m := range all {
		maps.Copy(together, m)
	}
	return slices.Sorted(maps.Keys(together))
}

// envReasons compares the variables the test asked for: what the recordings began with, and what
// a run would begin with now. It does not matter which value the test saw: a script may have
// made it out of the one that changed.
func (d *decider) envReasons(t *touched) []Reason {
	var out []Reason
	for asked := range t.env {
		names := []string{asked}
		if asked == "*" {
			names = keysOf(append([]map[string]string{d.in.New.Env}, t.starts...)...)
			if !d.in.New.EnvWhole {
				out = append(out, Reason{RowEnv, "all of it, and the new snapshot does not have all of it"})
			}
		}
		for _, name := range names {
			if !d.sameVariable(t, name) {
				out = append(out, Reason{RowEnv, name})
			}
		}
	}
	return out
}

func (d *decider) sameVariable(t *touched, name string) bool {
	now, set := d.in.New.Env[name]
	if !set && !d.in.New.EnvWhole {
		return false // nobody said that it is not set
	}
	for _, start := range t.starts {
		if was, wasSet := start[name]; was != now || wasSet != set {
			return false
		}
	}
	return true
}

func (d *decider) connReasons(t *touched) []Reason {
	var out []Reason
	for c := range t.conns {
		if !c.Recorded && !c.Nobody && !d.declared(c.Addr) {
			out = append(out, Reason{RowServer, c.Addr})
		}
	}
	return out
}

// declared tells whether an outside server is part of the build description. If its version
// changed, build() has already made every test run.
func (d *decider) declared(addr string) bool {
	for _, s := range d.in.Config.Servers {
		if _, ok := d.in.New.Build[s.Key]; ok && match(s.Addr, addr) {
			return true
		}
	}
	return false
}
