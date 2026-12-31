package plant

import (
	"fmt"
	"slices"
	"strings"

	"testreach/bench/internal/stats"
)

// Group counts the changes of one sort.
type Group struct {
	Name                      string
	Judged, NoCompile, Errors int
	Broke, BrokenTests        int
	// A change whose plan runs every test says nothing about skipping. The upper limit is over
	// the changes that broke a test and had at least one test skipped.
	RanAll, BrokeSkipping             int
	WrongChanges, WrongTests          int // the test breaks by itself too
	LeftChanges, LeftTests            int // only after an earlier test: the named gap
	WrongChangesB, WrongChangesBoth   int
	Selected, SelectedB, SelectedBoth int // tests, summed over the compiled changes
	Possible                          int // tests times compiled changes
	Upper                             float64
}

func (g *Group) add(r Result) {
	switch r.Status {
	case "nocompile":
		g.NoCompile++
		return
	case "error":
		g.Errors++
		return
	}
	g.Judged++
	g.Selected, g.Possible = g.Selected+len(r.Selected), g.Possible+r.Tests
	g.SelectedB, g.SelectedBoth = g.SelectedB+r.SelectedB, g.SelectedBoth+r.SelectedBoth
	skipping := len(r.Selected) < r.Tests
	g.RanAll += one(!skipping)
	if len(r.Broken) == 0 {
		return
	}
	g.BrokeSkipping += one(skipping)
	g.Broke, g.BrokenTests = g.Broke+1, g.BrokenTests+len(r.Broken)
	wrong, left, b, both := 0, 0, false, false
	for _, w := range r.Wrong {
		if w.Alone == "passes" {
			left++
			continue
		}
		wrong++
		b, both = b || w.SkippedByB, both || w.SkippedByBoth
	}
	g.WrongTests, g.LeftTests = g.WrongTests+wrong, g.LeftTests+left
	g.WrongChanges, g.LeftChanges = g.WrongChanges+one(wrong > 0), g.LeftChanges+one(left > 0)
	g.WrongChangesB, g.WrongChangesBoth = g.WrongChangesB+one(b), g.WrongChangesBoth+one(both)
}

func one(b bool) int {
	if b {
		return 1
	}
	return 0
}

// Summary is the whole study.
type Summary struct {
	Listed, Reached int // changes in the list, changes with a result
	Groups          []Group
}

// Sum adds the results up. listed is the length of the list: a part that is missing shows as
// changes not judged, never as a smaller study.
func Sum(listed int, results []Result) Summary {
	groups := []Group{{Name: "all"}, {Name: "library"}, {Name: "start-up"}, {Name: "test code"}, {Name: "other"}}
	seen := map[string]bool{}
	for _, r := range results {
		seen[r.Change.ID] = true
		in := []bool{true, r.Library, r.Startup, r.TestCode, !r.Library && !r.Startup && !r.TestCode}
		for i := range groups {
			if in[i] {
				groups[i].add(r)
			}
		}
	}
	for i := range groups {
		groups[i].Upper = stats.Upper(groups[i].WrongChanges, groups[i].BrokeSkipping, 0.95)
	}
	return Summary{Listed: listed, Reached: len(seen), Groups: groups}
}

func share(n, of int) float64 {
	if of == 0 {
		return 0
	}
	return 100 * float64(n) / float64(of)
}

// Text is the report for people.
func Text(header string, s Summary, results []Result) string {
	var b strings.Builder
	b.WriteString(header)
	fmt.Fprintf(&b, "\n%d of %d changes in the list were judged.\n\n", s.Reached, s.Listed)
	b.WriteString("group\tcompiled\tno compile\terrors\tran every test\tbroke a test\tbroke and skipped some\tbroken tests\twrong skips (changes/tests)\tonly after an earlier test (changes/tests)\ttests selected\n")
	for _, g := range s.Groups {
		fmt.Fprintf(&b, "%s\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d/%d\t%d/%d\t%.0f%%\n", g.Name, g.Judged, g.NoCompile, g.Errors,
			g.RanAll, g.Broke, g.BrokeSkipping, g.BrokenTests, g.WrongChanges, g.WrongTests, g.LeftChanges, g.LeftTests, share(g.Selected, g.Possible))
	}
	b.WriteString("\nA change can be in more than one of library, start-up and test code.\n\n")
	for _, g := range s.Groups[:3] {
		fmt.Fprintf(&b, "%s: %d of %d changes that broke a test and skipped a test had a wrong skip, so the true rate can still be up to %.1f%% for this mix of changes (95%%, one-sided).\n",
			g.Name, g.WrongChanges, g.BrokeSkipping, 100*g.Upper)
	}
	all := s.Groups[0]
	fmt.Fprintf(&b, "\nChanges with a wrong skip: %d with the deciding recordings, %d with the other order's, %d with both orders as the settings ask.\n",
		all.WrongChanges, all.WrongChangesB, all.WrongChangesBoth)
	fmt.Fprintf(&b, "Tests selected: %.0f%%, %.0f%%, %.0f%%.\n", share(all.Selected, all.Possible), share(all.SelectedB, all.Possible), share(all.SelectedBoth, all.Possible))
	lists(&b, results)
	b.WriteString(notCovered)
	return b.String()
}

func lists(b *strings.Builder, results []Result) {
	each := func(title string, line func(Result) string) {
		fmt.Fprintf(b, "\n%s\n", title)
		for _, r := range results {
			if l := line(r); l != "" {
				fmt.Fprintf(b, "  %s  %s  %s\n      %s\n", r.Change.ID, r.Change.Kind, r.Change.Where, l)
			}
		}
	}
	some := func(tests []string) string {
		if len(tests) > 8 {
			return fmt.Sprintf("%d tests: %s ...", len(tests), strings.Join(tests[:8], " "))
		}
		return strings.Join(tests, " ")
	}
	each("Every change, tests selected out of all:", func(r Result) string {
		if r.Status != "ok" {
			return ""
		}
		return fmt.Sprintf("selected %d of %d, broke %d, wrong skips %d", len(r.Selected), r.Tests, len(r.Broken), len(r.Wrong))
	})
	each("Wrong skips (and tests that broke only after an earlier test):", func(r Result) string {
		var out []string
		for _, w := range r.Wrong {
			out = append(out, fmt.Sprintf("%s (alone: %s, skipped by other order: %t, by both: %t)", w.Test, w.Alone, w.SkippedByB, w.SkippedByBoth))
		}
		return strings.Join(out, "; ")
	})
	each("The plan gave no answer or ran everything:", func(r Result) string {
		if a := r.Plans.A; a.NoAnswer != "" || len(a.Everything) > 0 {
			return tail(a.NoAnswer+" "+strings.Join(a.Everything, "; "), 200)
		}
		return ""
	})
	each("Broke a test:", func(r Result) string { return some(r.Broken) })
	each("Failed once, then passed (unstable):", func(r Result) string {
		var out []string
		for _, t := range r.Unstable {
			if !slices.Contains(r.Selected, t) {
				t += " (skipped by the plan)"
			}
			out = append(out, t)
		}
		return some(out)
	})
	each("Failed once, selected, not run again:", func(r Result) string { return some(r.Unconfirmed) })
	each("Fails without the change too:", func(r Result) string { return some(r.WithoutToo) })
	each("Not run, time over:", func(r Result) string { return some(r.NotRun) })
	each("Errors and changes that did not compile:", func(r Result) string {
		if r.Status == "ok" {
			return ""
		}
		return r.Status + ": " + tail(r.Error, 200)
	})
}

func tail(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > n {
		return s[len(s)-n:]
	}
	return s
}

const notCovered = `
To read by hand: the settings declare that protobuf hashes its own program file
(internal/detrand). The hash decides about a space and the order of two fields in protobuf text.
A wrong skip whose test fails only over that (logs/ID/alone-TEST.log) is caused by the
exception, and counts.
Not covered:
- Only the 55 tests of slice-list.tsv, on ARM. Not the other tests of Argo CD.
- No change of environment variables, of the build command, of tools or of the cluster.
- Data files only under testdata folders. Module files only in Go code and embedded files.
- A test that no planted bug broke says nothing about that test.
- The recordings are of one commit. Real commits change more than one place.
- A change that a test would only notice some of the time may show as unstable or not at all.
`
