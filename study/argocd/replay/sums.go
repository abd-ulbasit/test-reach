package main

import (
	"fmt"
	"strings"

	"testreach/internal/rule"
)

// answers is what was said about one commit: with both recordings fitted to it, with both as they
// are, with each fitted one alone, with both fitted so that no unwatched function ran, and by the
// two caches. same is by the prefix of a test program, see projects.go.
type answers struct {
	both       *rule.Plan
	asIs, a, b map[string]rule.Decision // by test
	best       map[string]rule.Decision
	same       map[string]bool // test programs whose result Go's cache would keep
	whole      bool            // a cache of all programs would keep every result
}

func index(p *rule.Plan) map[string]rule.Decision {
	out := map[string]rule.Decision{}
	for _, d := range p.Tests {
		out[d.Test] = d
	}
	return out
}

// because is the leading reason of a decision, as two columns.
func because(d rule.Decision) string {
	if len(d.Reasons) == 0 {
		return "\t"
	}
	return string(d.Reasons[0].Row) + "\t" + oneLine(d.Reasons[0].What)
}

// tally counts what one commit skips.
type tally struct {
	tests, skipped int
	seconds, saved float64
	asIs           int
	asIsSaved      float64
	best           int
	bestSaved      float64
	a, refusedByB  int
	b, refusedByA  int
	gocacheSaved   float64 // by test program, for studies with more than one
}

func (s *study) write(c commit, q answers) {
	var t tally
	runs := map[rule.Reason]int{} // how many tests of this part a difference makes run
	for _, d := range q.both.Tests {
		seconds, known := s.seconds[d.Test]
		if !known {
			continue // it does not pass without the recorder either
		}
		t.tests, t.seconds = t.tests+1, t.seconds+seconds
		for _, r := range d.Reasons {
			runs[r]++
		}
		if q.same[prefix(d.Test)] {
			t.gocacheSaved += seconds
		}
		if !d.Run {
			t.skipped, t.saved = t.skipped+1, t.saved+seconds
		}
		if !q.asIs[d.Test].Run {
			t.asIs, t.asIsSaved = t.asIs+1, t.asIsSaved+seconds
		}
		if !q.best[d.Test].Run {
			t.best, t.bestSaved = t.best+1, t.bestSaved+seconds
		}
		a, b := q.a[d.Test], q.b[d.Test]
		refusal := rule.Decision{} // what one recording knew and the other did not
		if !a.Run {
			t.a++
			if b.Run {
				t.refusedByB, refusal = t.refusedByB+1, b
			}
		}
		if !b.Run {
			t.b++
			if a.Run {
				t.refusedByA, refusal = t.refusedByA+1, a
			}
		}
		fmt.Fprintf(s.answers, "%s\t%s\t%s\t%s\t%s\t%s\t%d\t%s\t%s\t%s\n", c.sha[:10], d.Test, word(d.Run), word(q.asIs[d.Test].Run), word(a.Run), word(b.Run),
			len(d.Reasons), because(d), because(refusal), word(q.best[d.Test].Run))
	}
	for _, d := range q.both.Accounted {
		fmt.Fprintf(s.why, "%s\t%d\t%s\t%s\t%s\n", c.sha[:10], runs[rule.Reason{Row: d.Row, What: d.What}], d.Row, oneLine(d.What), oneLine(d.Why))
	}
	fmt.Fprintf(s.sums, "%s\t%s\t%d\t%d\t%.1f\t%.1f\t%d\t%.1f\t%s\t%s\t%d\t%d\t%d\t%d\t%s\t%d\t%.1f", c.sha[:10], c.kind, t.tests, t.skipped, t.seconds, t.saved,
		t.asIs, t.asIsSaved, word(len(q.same) < len(s.programs)), word(!q.whole), t.a, t.refusedByB, t.b, t.refusedByA, oneLine(strings.Join(q.both.Everything, "; ")), t.best, t.bestSaved)
	if len(s.programs) > 1 {
		fmt.Fprintf(s.sums, "\t%.1f", t.gocacheSaved)
	}
	fmt.Fprintln(s.sums)
}

func word(run bool) string {
	if run {
		return "run"
	}
	return "skip"
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }
