package plant

import (
	"errors"
	"fmt"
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
	selected, selectedA []string
	reasons             map[string][]string
	// fails says whether a test fails: with the change planted or not, on servers that ran
	// which tests before, and how often it has run before with and without the change.
	fails   func(test string, planted bool, before []string, runs int) bool
	down    bool // servers do not come up with the change
	noBuild bool
	noPlan  bool

	planted bool
	before  []string
	runs    map[string]int
	ran     []string // "test with" or "test without"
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
	answer := func(selected []string) Answer {
		a := Answer{Selected: map[string]bool{}, Reasons: f.reasons}
		for _, t := range selected {
			a.Selected[t] = true
		}
		return a
	}
	a := f.selected
	if f.selectedA != nil {
		a = f.selectedA
	}
	p := Plans{A: answer(a), B: answer(f.selected), Both: answer(f.selected)}
	if f.noPlan {
		p.Both.NoAnswer = "no answer"
	}
	return p, nil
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
	key := test + map[bool]string{true: " with", false: " without"}[f.planted]
	failed := f.fails != nil && f.fails(test, f.planted, f.before, f.runs[key])
	f.runs[key]++
	f.before, f.ran = append(f.before, test), append(f.ran, key)
	return !failed
}

var tests = []string{"A", "B", "C"}

func judge(f *fake) Result {
	return (&Judge{M: f, Tests: tests}).Judge(change.Change{ID: "x"})
}

func broken(names ...string) func(string, bool, []string, int) bool {
	return func(t string, planted bool, _ []string, _ int) bool { return planted && slices.Contains(names, t) }
}

func TestSkippedBreakIsAWrongSkip(t *testing.T) {
	r := judge(&fake{selected: []string{"A"}, fails: broken("B")})
	want := []Broken{{Test: "B", Skipped: true, SkippedByA: true, SkippedByB: true}}
	if r.Status != Judged || !reflect.DeepEqual(r.Missed(), want) || !r.Counted() {
		t.Fatalf("%+v", r)
	}
}

func TestSelectedBreakIsNoWrongSkip(t *testing.T) {
	r := judge(&fake{selected: []string{"B"}, fails: broken("B")})
	if r.Status != Judged || len(r.Broken) != 1 || len(r.Missed()) != 0 || !r.Counted() {
		t.Fatalf("%+v", r)
	}
}

// A skipped test must run whatever else there is to do. If it could not, the change has no
// verdict: it is not one that had no miss.
func TestSkippedTestThatDidNotRunLeavesNoVerdict(t *testing.T) {
	runs := 0
	f := &fake{selected: []string{"A"}, fails: broken("C")}
	j := &Judge{M: f, Tests: tests, Over: func() bool { runs++; return runs > 1 }}
	r := j.Judge(change.Change{ID: "x"})
	if r.Status != NotJudged || !reflect.DeepEqual(r.NotRun, []string{"C"}) || r.Counted() {
		t.Fatalf("%+v", r)
	}
	s := Sum([]string{"x"}, []Result{r})
	if g := s.Groups[0]; g.NotJudged != 1 || g.BrokeNothing != 0 || !reflect.DeepEqual(s.Unfinished, []string{"x"}) {
		t.Fatalf("%+v", s)
	}
}

// The report must show from the logged runs that the skipped tests ran, not only say so.
func TestEveryRunIsLoggedAndTheReportShowsIt(t *testing.T) {
	r := judge(&fake{selected: []string{"A"}, fails: broken("B")})
	var got []string
	for _, a := range r.Runs {
		got = append(got, fmt.Sprint(a.Test, " ", a.Run, " ", a.Passed))
	}
	want := []string{"B first false", "B second false", "C first true", "B without true", "B without true"}
	if !reflect.DeepEqual(got, want) || !reflect.DeepEqual(r.Skipped, []string{"B", "C"}) || r.SkippedRan() != 2 {
		t.Fatalf("%v %v %d", got, r.Skipped, r.SkippedRan())
	}
	report := func(r Result) string { return Text("", Sum(nil, []Result{r}), []Result{r}) }
	if text := report(r); !strings.Contains(text, "2 of 2 skipped tests") || strings.Contains(text, "NOT EVERY") {
		t.Fatal(text)
	}
	r.Runs = r.Runs[:2] // the runs of C are lost
	if text := report(r); !strings.Contains(text, "1 of 2 skipped tests") || !strings.Contains(text, "NOT EVERY SKIPPED TEST HAS A LOGGED RUN: x") {
		t.Fatal(text)
	}
	down := judge(&fake{down: true, selected: []string{"A"}})
	if text := report(down); down.SkippedRan() != 2 || !strings.Contains(text, "2 of these could not start") {
		t.Fatal(text)
	}
}

func TestSkippedTestsRunBeforeSelectedOnes(t *testing.T) {
	f := &fake{selected: []string{"A"}}
	judge(f)
	if want := []string{"B with", "C with", "A with"}; !reflect.DeepEqual(f.ran, want) {
		t.Fatalf("%v", f.ran)
	}
}

// A skipped test counts as missed only if it fails twice with the change and passes twice
// without it.
func TestWhatCountsAsAMiss(t *testing.T) {
	once := judge(&fake{selected: []string{"A"}, fails: func(t string, p bool, _ []string, runs int) bool { return p && t == "B" && runs == 0 }})
	if len(once.Broken) != 0 || !reflect.DeepEqual(once.Once, []string{"B"}) || once.Counted() {
		t.Fatalf("failed once: %+v", once)
	}
	always := judge(&fake{selected: []string{"A"}, fails: func(t string, _ bool, _ []string, _ int) bool { return t == "B" }})
	if len(always.Broken) != 0 || !reflect.DeepEqual(always.WithoutToo, []string{"B"}) {
		t.Fatalf("fails without too: %+v", always)
	}
	second := judge(&fake{selected: []string{"A"}, fails: func(t string, p bool, _ []string, runs int) bool {
		return t == "B" && (p || runs == 1)
	}})
	if len(second.Broken) != 0 || !reflect.DeepEqual(second.WithoutToo, []string{"B"}) {
		t.Fatalf("fails the second time without: %+v", second)
	}
	first := judge(&fake{selected: []string{"A"}, fails: func(t string, p bool, _ []string, runs int) bool {
		return t == "B" && (p || runs == 0)
	}})
	if len(first.Broken) != 0 || !reflect.DeepEqual(first.WithoutToo, []string{"B"}) {
		t.Fatalf("fails the first time without: %+v", first)
	}
}

func TestSelectedRunUntilOneIsProvenFunctionReasonsFirst(t *testing.T) {
	f := &fake{selected: []string{"A", "B"}, fails: broken("B", "A"),
		reasons: map[string][]string{"A": {"file x"}, "B": {"function y"}}}
	r := judge(f)
	want := []string{"C with", "B with", "B with", "B without", "B without"}
	if !reflect.DeepEqual(f.ran, want) || len(r.Broken) != 1 || r.Broken[0].Test != "B" {
		t.Fatalf("%v %+v", f.ran, r)
	}
}

// A failure that the unchanged version shows too proves nothing: go on with the selected ones.
func TestGoesOnAfterAFailureThatIsNotTheChanges(t *testing.T) {
	r := judge(&fake{selected: []string{"A", "B"}, fails: func(t string, p bool, _ []string, _ int) bool { return t == "A" || p && t == "B" }})
	if len(r.Broken) != 1 || r.Broken[0].Test != "B" || !reflect.DeepEqual(r.WithoutToo, []string{"A"}) {
		t.Fatalf("%+v", r)
	}
}

// A change that chooses everything is not run and is no part of the limit.
func TestChoosingEverythingIsNotInTheLimit(t *testing.T) {
	f := &fake{selected: tests, fails: broken("B")}
	r := judge(f)
	if r.Status != All || len(f.ran) != 0 || r.Counted() {
		t.Fatalf("%v %+v", f.ran, r)
	}
	g := Sum([]string{"x"}, []Result{r}).Groups[0]
	if g.All != 1 || g.Counted != 0 || g.BrokeNothing != 0 || g.Upper != 1 {
		t.Fatalf("%+v", g)
	}
	// Also a result that was run and chose everything, from any other source, is not counted.
	r.Status, r.Broken = Judged, []Broken{{Test: "B"}}
	if r.Counted() {
		t.Fatal("a change that chose everything was counted")
	}
}

func TestNoAnswerAndNoCompileAreNotRun(t *testing.T) {
	none, bad := &fake{noPlan: true}, &fake{noBuild: true}
	if r := judge(none); r.Status != NoAnswer || len(none.ran) != 0 {
		t.Fatalf("%+v", r)
	}
	if r := judge(bad); r.Status != NoCompile {
		t.Fatalf("%+v", r)
	}
}

// The planted mistake: after the plan answered, one chosen test is taken out, for one change.
func TestSabotageShowsAsAWrongSkip(t *testing.T) {
	sab := Sabotage{Change: "x", Test: "B"}
	run := func(id string) Result {
		j := &Judge{M: &fake{selected: []string{"A", "B"}, fails: broken("B")}, Tests: tests, Sabotage: sab}
		return j.Judge(change.Change{ID: id})
	}
	hit, other := run("x"), run("y")
	if len(hit.Missed()) != 1 || hit.Missed()[0].Test != "B" || hit.Removed != "B" || hit.Chosen != 1 {
		t.Fatalf("%+v", hit)
	}
	if len(other.Missed()) != 0 || other.Removed != "" || other.Sabotage != "x:B" {
		t.Fatalf("%+v", other)
	}
	results := []Result{other, hit}
	text := Text("h\n", Sum([]string{"y", "x"}, results), results)
	lines := strings.Split(text, "\n")
	if !strings.HasPrefix(lines[0], "SABOTAGED RUN") || !strings.HasPrefix(lines[1], "SABOTAGE DONE: B was chosen for x") {
		t.Fatal(text)
	}
}

func TestSabotageIsRefusedOutsideATrial(t *testing.T) {
	round, try := "seed: 1\n", "A TRIAL, NOT THE ROUND: x\n"
	dirty := []Result{{}, {Sabotage: "x:B"}}
	if Refuse(round, Sabotaged(dirty)) == nil || Refuse(try, Sabotaged(dirty)) != nil || Refuse(round, Sabotaged(dirty[:1])) != nil {
		t.Fatal("wrong refusal")
	}
	for _, bad := range []string{"x", "x:", ":B"} {
		if _, err := ParseSabotage(bad); err == nil {
			t.Errorf("%q was read", bad)
		}
	}
}

func TestOneOrderIsReportedNextToBoth(t *testing.T) {
	r := judge(&fake{selected: []string{"B"}, selectedA: []string{}, fails: broken("B")})
	g := Sum([]string{"x"}, []Result{r}).Groups[0]
	if g.Missed != 0 || g.MissedA != 1 || g.MissedB != 0 {
		t.Fatalf("%+v", g)
	}
}

func TestServersThatDoNotStartBreakEveryTest(t *testing.T) {
	r := judge(&fake{down: true, selected: []string{"A"}})
	if !r.ServersDown || len(r.Missed()) != 2 {
		t.Fatalf("%+v", r)
	}
}

func TestSettleKeepsAWrongSkipAndTheFirstVerdict(t *testing.T) {
	result := func(id, status string, skipped bool) Result {
		r := Result{Change: change.Change{ID: id}, Status: status}
		if skipped {
			r.Broken = []Broken{{Test: "A", Skipped: true}}
		}
		return r
	}
	got := Settle([]Result{result("1", Judged, false), result("2", NotJudged, false), result("3", NotJudged, true),
		result("1", Judged, true), result("2", Judged, false), result("3", Judged, false), result("2", All, false)})
	if len(got[0].Broken) != 1 || got[1].Status != Judged || len(got[2].Broken) != 1 {
		t.Fatalf("%+v", got)
	}
}

func TestReportNamesAMissInTheFirstLineAndTheChangesLeft(t *testing.T) {
	results := []Result{
		{Change: change.Change{ID: "1"}, Status: Judged, Library: true, Tests: 3, Chosen: 1, Broken: []Broken{{Test: "A", Skipped: true}}},
		{Change: change.Change{ID: "3"}, Status: All, Tests: 3, Chosen: 3},
	}
	s := Sum([]string{"1", "2", "3", "4"}, results)
	text := Text("h\n", s, results)
	if !strings.HasPrefix(text, "WRONG SKIPS: 1 of 1") || !reflect.DeepEqual(s.Unfinished, []string{"2"}) || s.NotTried != 1 {
		t.Fatalf("%+v\n%s", s, text)
	}
	for _, want := range []string{"Up to the last one tried, 1 have no verdict: 2\nAfter it, 1 more are not tried.", "can not be a wrong skip", "1 of 60 counted changes, 1 of 20", "Every test run got fresh servers"} {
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
