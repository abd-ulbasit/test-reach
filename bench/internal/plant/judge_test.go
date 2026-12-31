package plant

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"testreach/bench/internal/change"
	"testreach/bench/internal/reach"
)

// fake is a machine whose tests end as the rules below say.
type fake struct {
	selected []string
	// fails says whether a test fails: with the change planted or not, after which tests since
	// the last start, and how often it has run before.
	fails   func(test string, planted bool, before []string, runs int) bool
	down    bool // servers do not come up with the change
	noBuild bool

	planted bool
	before  []string
	runs    map[string]int
}

func (f *fake) Apply(change.Change) error { f.planted = true; return nil }
func (f *fake) Undo() error               { f.planted = false; return nil }
func (f *fake) Build() error {
	if f.noBuild {
		return ErrNoCompile
	}
	return nil
}
func (f *fake) Plan([]string) (Plans, error) {
	a := Answer{Selected: map[string]bool{}}
	for _, t := range f.selected {
		a.Selected[t] = true
	}
	return Plans{A: a, B: a, Both: a}, nil
}
func (f *fake) Restart() error {
	f.before = nil
	if f.down && f.planted {
		return errors.New("down")
	}
	return nil
}
func (f *fake) Run(test, _ string, _ time.Duration) bool {
	if f.runs == nil {
		f.runs = map[string]int{}
	}
	failed := f.fails(test, f.planted, f.before, f.runs[test])
	f.runs[test]++
	f.before = append(f.before, test)
	return !failed
}

func judge(f *fake) Result {
	j := &Judge{M: f, Tests: []string{"A", "B", "C"}, Pass: time.Hour, ConfirmSelected: 5}
	return j.Judge(change.Change{ID: "x"})
}

func broken(names ...string) func(string, bool, []string, int) bool {
	return func(t string, planted bool, _ []string, _ int) bool { return planted && slices.Contains(names, t) }
}

func TestSelectedBreakIsNoWrongSkip(t *testing.T) {
	r := judge(&fake{selected: []string{"B"}, fails: broken("B")})
	if r.Status != "ok" || !reflect.DeepEqual(r.Broken, []string{"B"}) || len(r.Wrong) != 0 {
		t.Fatalf("%+v", r)
	}
}

func TestSkippedBreakIsAWrongSkip(t *testing.T) {
	r := judge(&fake{selected: []string{"A"}, fails: broken("B")})
	want := []Wrong{{Test: "B", SkippedByB: true, SkippedByBoth: true}}
	if !reflect.DeepEqual(r.Wrong, want) {
		t.Fatalf("%+v", r.Wrong)
	}
}

// The planted mistake: the plan skips a test that it had selected.
func TestSabotageShowsAsAWrongSkip(t *testing.T) {
	f := &fake{selected: []string{"B"}, fails: broken("B")}
	j := &Judge{M: f, Tests: []string{"A", "B", "C"}, Pass: time.Hour, ConfirmSelected: 5, Sabotage: true}
	if r := j.Judge(change.Change{}); len(r.Wrong) != 1 || r.Wrong[0].Test != "B" {
		t.Fatalf("%+v", r)
	}
}

func TestFailedOnceThenPassedIsUnstable(t *testing.T) {
	r := judge(&fake{fails: func(t string, planted bool, _ []string, runs int) bool { return planted && t == "B" && runs == 0 }})
	if len(r.Broken) != 0 || len(r.Wrong) != 0 || !reflect.DeepEqual(r.Unstable, []string{"B"}) {
		t.Fatalf("%+v", r)
	}
}

// A change that breaks many tests can use up its time. The skipped ones must have run by then.
func TestSkippedTestsRunWhenTheTimeIsOver(t *testing.T) {
	f := &fake{selected: []string{"A", "B"}, fails: broken("C")}
	j := &Judge{M: f, Tests: []string{"A", "B", "C"}, Pass: -1, ConfirmSelected: 5}
	r := j.Judge(change.Change{})
	if !reflect.DeepEqual(r.NotRun, []string{"A", "B"}) || len(r.Wrong) != 1 || r.Wrong[0].Test != "C" {
		t.Fatalf("%+v", r)
	}
}

// The settings say that tests are isolated, so no test may see what an earlier one left.
func TestEveryRunOfATestGetsFreshServers(t *testing.T) {
	f := &fake{fails: func(_ string, _ bool, before []string, _ int) bool { return len(before) > 0 }}
	if r := judge(f); len(r.Broken) != 0 || len(r.Unstable) != 0 {
		t.Fatalf("a test ran on servers that an earlier one had used: %+v", r)
	}
}

func TestFailingWithoutTheChangeIsNotCounted(t *testing.T) {
	r := judge(&fake{fails: func(t string, _ bool, _ []string, _ int) bool { return t == "B" }})
	if len(r.Broken) != 0 || len(r.Wrong) != 0 || !reflect.DeepEqual(r.WithoutToo, []string{"B"}) {
		t.Fatalf("%+v", r)
	}
}

func TestServersDownBreaksEveryTest(t *testing.T) {
	r := judge(&fake{down: true, selected: []string{"A"}, fails: broken()})
	if !r.ServersDown || len(r.Broken) != 3 || len(r.Wrong) != 2 {
		t.Fatalf("%+v", r)
	}
}

func TestNoCompileIsNotCounted(t *testing.T) {
	r := judge(&fake{noBuild: true})
	if s := Sum(2, []Result{r}); r.Status != "nocompile" || s.Groups[0].Judged != 0 || s.Groups[0].NoCompile != 1 || s.Reached != 1 {
		t.Fatalf("%+v %+v", r, s)
	}
}

func TestSumCountsChangesAndTheNamedGapApart(t *testing.T) {
	results := []Result{
		{Change: change.Change{ID: "1"}, Status: "ok", Library: true, Tests: 3, Broken: []string{"A", "B"},
			Wrong: []Wrong{{Test: "A", SkippedByB: true}}},
		{Change: change.Change{ID: "2"}, Status: "ok", Tests: 3, Selected: []string{"A"}, Broken: []string{"A"}},
		{Change: change.Change{ID: "3"}, Status: "ok", Tests: 3},
		{Change: change.Change{ID: "4"}, Status: "ok", Tests: 1, Selected: []string{"A"}, Broken: []string{"A"}},
	}
	g := Sum(5, results).Groups
	if g[0].Broke != 3 || g[0].BrokeSkipping != 2 || g[0].RanAll != 1 || g[0].WrongChanges != 1 || g[0].WrongTests != 1 ||
		g[0].WrongChangesB != 1 || g[0].WrongChangesBoth != 0 || g[1].Broke != 1 || g[4].Judged != 3 {
		t.Fatalf("%+v", g)
	}
	text := Text("h\n", Sum(5, results), results)
	for _, want := range []string{"4 of 5 changes", "1 of 2 changes that broke a test and skipped a test had a wrong skip", "selected 1 of 1", "A (skipped by other order too: true", "Every test got fresh servers"} {
		if !strings.Contains(text, want) {
			t.Errorf("report does not say %q:\n%s", want, text)
		}
	}
}

func TestPartialDropsWhatEveryTestUsed(t *testing.T) {
	got := Partial([]reach.Usage{
		{Funcs: []string{"all", "a"}, Files: []string{"x/testdata/f", "x/plain"}},
		{Funcs: []string{"all"}},
	})
	if !reflect.DeepEqual(got.Funcs, []string{"a"}) || !reflect.DeepEqual(got.Files, []string{"x/testdata/f"}) {
		t.Fatalf("%+v", got)
	}
}

func TestClassify(t *testing.T) {
	at := func(path, kind string) []bool {
		l, s, tc := classify(change.Change{Kind: kind, Edits: []change.Edit{{Path: path}}})
		return []bool{l, s, tc}
	}
	if !reflect.DeepEqual(at("gomod/x@v1/a.go", "new init()"), []bool{true, true, false}) ||
		!reflect.DeepEqual(at("argo-cd/test/e2e/fixture/a.go", "function body"), []bool{false, false, true}) {
		t.Fatal("wrong group")
	}
}
