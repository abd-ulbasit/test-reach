// Package report turns result lines into the report.
//
// It exists to say honestly what was measured. It never calls a rule safe: it says how many
// changes were missed and how high the true rate can still be.
package report

import (
	"slices"

	"testreach/bench/internal/reach"
	"testreach/bench/internal/run"
	"testreach/bench/internal/stats"
)

// Row counts the changes of one kind.
type Row struct {
	Kind       string
	Changes    int // compiled and judged
	NoCompile  int
	Errors     int
	Broke      int // changes that broke at least one test and got an answer
	WrongSkips int // changes with a wrong skip
	Failed     int // broken tests
	Missed     int // broken tests that would have been skipped
	NoAnswer   int // changes for which the tool gave no answer, so every test was selected
	Selected   int
	Tests      int
	Upper      float64 // upper limit of the miss rate, over changes that broke something
	Shared     Shared
}

// Shared counts the same changes judged with servers that all tests share.
type Shared struct {
	Changes, Broke, WrongSkips int
	Selected, Tests            int
	Upper                      float64
}

// Miss is one change with a wrong skip.
type Miss struct {
	ID, Kind, Where, Desc string
	Tests                 []string
	Output                string // end of the output of the first missed test
}

// Trap is how one hand-written change went.
type Trap struct {
	ID, Row, Desc string
	Expected      []string
	Broke         []string
	Missed        []string
	AsWritten     bool // exactly the expected tests broke
	Gap           bool // aims at a known gap of the design
}

// Tooth says whether switching off one line of the rule was noticed.
type Tooth struct {
	Row     string
	Changes []string // changes with a wrong skip only when the row is off
}

// Report is everything.
type Report struct {
	Header      map[string]string
	Ledger      *Sum   // every run ever made, nil if it was not read
	Gaps        []Miss // wrong skips of changes that aim at a known gap of the design
	Hidden      []Miss // selected tests that pass in the reduced run and fail in the full one
	Random      []Row  // per project and kind, with a total per project
	Traps       []Trap
	Teeth       []Tooth
	WrongSkips  []Miss
	Unconfirmed []Miss   // failed once of twice, and not selected
	Errors      []string // the run is not complete while there are any
	NoAnswers   []string // what the tool said when it had no answer, each once
	Answered    int      // changes it did answer
}

// Build makes the report from result lines.
func Build(header map[string]string, results []run.Result) Report {
	rep := Report{Header: header}
	rows := map[string]*Row{}
	var order []string
	for _, r := range results {
		if r.Status == "error" {
			rep.Errors = append(rep.Errors, r.Change.ID+": "+r.Error)
		}
		rep.misses(r)
		rep.answer(r)
		if r.Change.Trap {
			rep.trap(r)
			continue
		}
		for _, key := range []string{r.Change.Project + ": " + r.Change.Kind, r.Change.Project + ": TOTAL"} {
			if rows[key] == nil {
				rows[key] = &Row{Kind: key}
				order = append(order, key)
			}
			rows[key].count(r)
		}
	}
	slices.Sort(order)
	for _, key := range order {
		row := rows[key]
		row.Upper = stats.Upper(row.WrongSkips, row.Broke, 0.95)
		row.Shared.Upper = stats.Upper(row.Shared.WrongSkips, row.Shared.Broke, 0.95)
		rep.Random = append(rep.Random, *row)
	}
	rep.teeth(results)
	return rep
}

func (row *Row) count(r run.Result) {
	switch r.Status {
	case "nocompile":
		row.NoCompile++
		return
	case "error":
		row.Errors++
		return
	}
	row.Changes++
	if r.NoAnswer != "" {
		row.NoAnswer++
	}
	row.Tests += r.Tests
	row.Selected += len(r.Selected)
	row.Failed += len(r.Failed)
	row.Missed += len(r.Missed)
	if len(r.Failed) > 0 && r.NoAnswer == "" { // without an answer nothing can be missed
		row.Broke++
	}
	if len(r.Missed) > 0 {
		row.WrongSkips++
	}
	if r.Shared != nil {
		row.Shared.count(r)
	}
}

func (s *Shared) count(r run.Result) {
	s.Changes++
	s.Tests += r.Tests
	s.Selected += r.Shared.Selected
	if len(r.Shared.Failed) > 0 && r.Shared.NoAnswer == "" {
		s.Broke++
	}
	if len(r.Shared.Missed) > 0 {
		s.WrongSkips++
	}
}

func (rep *Report) misses(r run.Result) {
	miss := func(tests []string) Miss {
		c := r.Change
		return Miss{ID: c.ID, Kind: c.Kind, Where: c.Where, Desc: c.Desc, Tests: tests, Output: r.Outputs[tests[0]]}
	}
	switch {
	case len(r.Missed) == 0:
	case r.Change.Gap != "":
		rep.Gaps = append(rep.Gaps, miss(r.Missed))
	default:
		rep.WrongSkips = append(rep.WrongSkips, miss(r.Missed))
	}
	if s := r.Shared; s != nil {
		c := r.Change
		of := func(tests []string) Miss {
			return Miss{ID: c.ID, Kind: c.Kind + ", tests share servers", Where: c.Where, Desc: c.Desc, Tests: tests, Output: s.Outputs[tests[0]]}
		}
		if len(s.Missed) > 0 {
			rep.WrongSkips = append(rep.WrongSkips, of(s.Missed))
		}
		if len(s.MissedUnconfirmed) > 0 {
			rep.Unconfirmed = append(rep.Unconfirmed, of(s.MissedUnconfirmed))
		}
	}
	if len(r.Hidden) > 0 {
		rep.Hidden = append(rep.Hidden, miss(r.Hidden))
	}
	if len(r.MissedUnconfirmed) > 0 {
		rep.Unconfirmed = append(rep.Unconfirmed, miss(r.MissedUnconfirmed))
	}
}

func (rep *Report) trap(r run.Result) {
	broke, missed, alone := r.Failed, r.Missed, true
	if r.Change.Shared { // with servers of its own no test may break
		alone = len(r.Failed) == 0 && r.Shared != nil && len(r.Shared.Unconfirmed) == 0
		if r.Shared != nil {
			broke, missed = r.Shared.Failed, r.Shared.Missed
		}
	}
	want := slices.Sorted(slices.Values(r.Change.Expect))
	got := slices.Sorted(slices.Values(broke))
	rep.Traps = append(rep.Traps, Trap{ID: r.Change.ID, Row: r.Change.Row, Desc: r.Change.Desc,
		Expected: want, Broke: got, Missed: missed, Gap: r.Change.Gap != "",
		AsWritten: r.Status == "ok" && slices.Equal(want, got) && alone && len(r.Unconfirmed) == 0})
}

// teeth: a row is tested when switching it off misses a test that the whole rule selects.
func (rep *Report) teeth(results []run.Result) {
	for _, row := range reach.Rows {
		t := Tooth{Row: row}
		for _, r := range results {
			if slices.ContainsFunc(r.Without[row], func(test string) bool { return !slices.Contains(r.Missed, test) }) {
				t.Changes = append(t.Changes, r.Change.ID)
			}
		}
		rep.Teeth = append(rep.Teeth, t)
	}
}

// gapless says whether one of these does not come from a change that aims at a known gap.
func (rep *Report) gapless(list []Miss) bool {
	return slices.ContainsFunc(list, func(m Miss) bool {
		return !slices.ContainsFunc(rep.Traps, func(t Trap) bool { return t.ID == m.ID && t.Gap })
	})
}

func (rep *Report) answer(r run.Result) {
	if s := r.Shared; r.Status == "ok" && s != nil && s.NoAnswer != "" && !slices.Contains(rep.NoAnswers, "shared servers: "+s.NoAnswer) {
		rep.NoAnswers = append(rep.NoAnswers, "shared servers: "+s.NoAnswer)
	}
	switch {
	case r.Status != "ok":
	case r.NoAnswer == "":
		rep.Answered++
	case !slices.Contains(rep.NoAnswers, r.NoAnswer):
		rep.NoAnswers = append(rep.NoAnswers, r.NoAnswer)
	}
}

// Bad says why the run must not be taken as passed, "" if nothing was found against it.
func (rep *Report) Bad() string {
	switch {
	case rep.Answered == 0 && len(rep.NoAnswers) > 0:
		return "the tool gave no answer for any change, so nothing was judged"
	case len(rep.Errors) > 0:
		return "some changes ended in an error"
	case len(rep.WrongSkips) > 0:
		return "there are wrong skips"
	case len(rep.Hidden) > 0 && rep.gapless(rep.Hidden):
		return "a skip hid a failure"
	case slices.ContainsFunc(rep.Traps, func(t Trap) bool { return !t.AsWritten }):
		return "some traps did not break what they should"
	}
	return ""
}
