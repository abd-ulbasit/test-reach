package plant

import (
	"testreach/bench/internal/stats"
)

// The goal of the study.
const (
	GoalCounted        = 60 // changes that broke a test and skipped at least one
	GoalLibraryStartup = 20 // of them in libraries or start-up code
)

// Group counts the changes of one sort.
type Group struct {
	Name string
	// Planted is every change that was tried. The next six say what became of those that do
	// not count, and Counted is the rest.
	Planted, All, NoAnswer, NoCompile, BrokeNothing, NotJudged, Errors int
	Counted                                                            int // broke a test and skipped one
	Missed, MissedTests                                                int // counted changes with a wrong skip
	MissedA, MissedB                                                   int // changes with a broken test that one order's plan skips
	Upper                                                              float64
}

func (g *Group) add(r Result) {
	g.Planted++
	if r.Counted() {
		g.Counted++
		a, b := false, false
		for _, t := range r.Broken {
			a, b = a || t.SkippedByA, b || t.SkippedByB
		}
		m := len(r.Missed())
		g.Missed, g.MissedTests = g.Missed+one01(m > 0), g.MissedTests+m
		g.MissedA, g.MissedB = g.MissedA+one01(a), g.MissedB+one01(b)
		return
	}
	switch r.Status {
	case All:
		g.All++
	case NoAnswer:
		g.NoAnswer++
	case NoCompile:
		g.NoCompile++
	case NotJudged:
		g.NotJudged++
	case Failed:
		g.Errors++
	default:
		g.BrokeNothing++
	}
}

func one01(b bool) int {
	if b {
		return 1
	}
	return 0
}

// Summary is the whole study.
type Summary struct {
	Listed     int
	Unfinished []string // changes of the list, up to the last one tried, without a verdict
	NotTried   int      // changes of the list after that
	Groups     []Group
}

// Settle keeps one result per change from the results of all jobs, oldest first. A proven
// wrong skip stays whatever else happened; otherwise the first verdict stands, and a change
// that could not be judged may be judged later.
func Settle(results []Result) []Result {
	var order []string
	kept := map[string]Result{}
	for _, r := range results {
		id := r.Change.ID
		old, seen := kept[id]
		if !seen {
			order = append(order, id)
		}
		if !seen || len(old.Missed()) == 0 && (len(r.Missed()) > 0 || old.Status == NotJudged || old.Status == Failed) {
			kept[id] = r
		}
	}
	out := make([]Result, len(order))
	for i, id := range order {
		out[i] = kept[id]
	}
	return out
}

// Sum adds settled results up. list is the ids of the committed list, in order.
func Sum(list []string, results []Result) Summary {
	groups := []Group{{Name: "all"}, {Name: "library or start-up"}, {Name: "library"}, {Name: "start-up"}, {Name: "other"}}
	verdict := map[string]bool{}
	tried := map[string]bool{}
	for _, r := range results {
		tried[r.Change.ID] = true
		verdict[r.Change.ID] = r.Status != NotJudged && r.Status != Failed || r.Counted()
		early := r.Library || r.Startup
		for i, in := range []bool{true, early, r.Library, r.Startup, !early} {
			if in {
				groups[i].add(r)
			}
		}
	}
	for i := range groups {
		groups[i].Upper = stats.Upper(groups[i].Missed, groups[i].Counted, 0.95)
	}
	s := Summary{Listed: len(list), Groups: groups}
	last := -1
	for i, id := range list {
		if tried[id] {
			last = i
		}
	}
	for _, id := range list[:last+1] {
		if !verdict[id] {
			s.Unfinished = append(s.Unfinished, id)
		}
	}
	s.NotTried = len(list) - last - 1
	return s
}
