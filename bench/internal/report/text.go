package report

import (
	"fmt"
	"io"
	"slices"
	"strings"
)

// Limit is the one sentence the report says about a rate.
func Limit(missed, broke int, upper float64) string {
	if broke == 0 {
		return "no change broke a test, so this says nothing about the miss rate"
	}
	return fmt.Sprintf("%d of %d missed, so the true rate can still be up to %.1f%% for this mix of changes",
		missed, broke, 100*upper)
}

// Text writes the report for people.
func (rep *Report) Text(w io.Writer) {
	for _, k := range slices.Sorted(mapKeys(rep.Header)) {
		fmt.Fprintf(w, "%s: %s\n", k, rep.Header[k])
	}
	if len(rep.Errors) > 0 {
		fmt.Fprintf(w, "\nINCOMPLETE: %d changes ended in an error\n%s\n", len(rep.Errors), strings.Join(rep.Errors, "\n"))
	}
	if len(rep.NoAnswers) > 0 {
		fmt.Fprintf(w, "\nThe tool gave no answer for some changes (all tests selected, so nothing can be missed, and they do not count in the rate):\n  %s\n",
			strings.Join(rep.NoAnswers[:min(len(rep.NoAnswers), 5)], "\n  "))
	}
	rep.random(w)
	rep.ledger(w)
	rep.traps(w)
	rep.teethText(w)
	fmt.Fprintln(w, "\nNot covered by any of this: the clock, random numbers, thread timing, and what an earlier test\n"+
		"left behind in another service or in a cluster.")
	missList(w, "Wrong skips", rep.WrongSkips)
	missList(w, "Wrong skips through a known gap of the design", rep.Gaps)
	missList(w, "Failure hidden by a skip (selected, failed in the full run, passed in the reduced run)", rep.Hidden)
	missList(w, "Failed once of two runs and not selected (not counted above)", rep.Unconfirmed)
}

func mapKeys(m map[string]string) func(func(string) bool) {
	return func(yield func(string) bool) {
		for k := range m {
			if !yield(k) {
				return
			}
		}
	}
}

func (rep *Report) random(w io.Writer) {
	fmt.Fprintf(w, "\nRandom changes (wrong = changes with a wrong skip)\n")
	fmt.Fprintf(w, "%-42s %7s %9s %6s %5s %9s\n", "kind", "changes", "nocompile", "broke", "wrong", "selected")
	for _, r := range rep.Random {
		share := "-"
		if r.Tests > 0 {
			share = fmt.Sprintf("%.1f%%", 100*float64(r.Selected)/float64(r.Tests))
		}
		fmt.Fprintf(w, "%-42s %7d %9d %6d %5d %9s\n", r.Kind, r.Changes, r.NoCompile, r.Broke, r.WrongSkips, share)
	}
	for _, r := range rep.Random {
		fmt.Fprintf(w, "%s: %s\n", r.Kind, Limit(r.WrongSkips, r.Broke, r.Upper))
	}
	for _, r := range rep.Random {
		if s := r.Shared; s.Tests > 0 && strings.HasSuffix(r.Kind, ": TOTAL") {
			fmt.Fprintf(w, "%s, when all tests share the servers, so that all run or none: %.1f%% selected. %s\n",
				r.Kind, 100*float64(s.Selected)/float64(s.Tests), Limit(s.WrongSkips, s.Broke, s.Upper))
		}
	}
}

func (rep *Report) ledger(w io.Writer) {
	if rep.Ledger == nil {
		return
	}
	s := rep.Ledger
	fmt.Fprintf(w, "\nEvery run ever made (ledger): %d versions of tool and benchmark, %d random changes, %d broke a test.\n",
		s.Versions, s.Changes, s.Broke)
	fmt.Fprintf(w, "All runs together: %s\n", Limit(s.Missed, s.Broke, s.Upper))
}

func (rep *Report) traps(w io.Writer) {
	broke, missed, odd := 0, 0, 0
	for _, t := range rep.Traps {
		if len(t.Broke) > 0 {
			broke++
		}
		if len(t.Missed) > 0 {
			missed++
		}
		if !t.AsWritten {
			odd++
		}
	}
	fmt.Fprintf(w, "\nTraps (written by hand, so no rate is computed): %d run, %d broke a test, %d with a wrong skip, %d not as written\n",
		len(rep.Traps), broke, missed, odd)
	for _, t := range rep.Traps {
		if !t.AsWritten {
			fmt.Fprintf(w, "  NOT AS WRITTEN %s (%s): expected %v, broke %v\n", t.ID, t.Desc, t.Expected, t.Broke)
		}
	}
}

func (rep *Report) teethText(w io.Writer) {
	fmt.Fprintf(w, "\nTeeth: each line of the rule switched off\n")
	for _, t := range rep.Teeth {
		if len(t.Changes) == 0 {
			fmt.Fprintf(w, "  %-15s not tested by this benchmark\n", t.Row)
			continue
		}
		fmt.Fprintf(w, "  %-15s noticed by %d changes, for example %s\n", t.Row, len(t.Changes), t.Changes[0])
	}
}

func missList(w io.Writer, title string, misses []Miss) {
	fmt.Fprintf(w, "\n%s: %d changes\n", title, len(misses))
	for _, m := range misses {
		fmt.Fprintf(w, "- %s [%s] %s: %s\n  missed: %s\n  output: %s\n", m.ID, m.Kind, m.Where, m.Desc,
			strings.Join(m.Tests, " "), strings.ReplaceAll(strings.TrimSpace(m.Output), "\n", "\n    "))
	}
}
