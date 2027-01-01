package plant

import (
	"fmt"
	"slices"
	"strings"
)

// Text is the report for people. A wrong skip is named in the first line.
func Text(header string, s Summary, results []Result) string {
	var b strings.Builder
	all := s.Groups[0]
	b.WriteString(warning(results))
	if all.Missed == 0 {
		fmt.Fprintf(&b, "No wrong skip seen in %d changes that broke a test and skipped one.\n", all.Counted)
	} else {
		fmt.Fprintf(&b, "WRONG SKIPS: %d of %d changes that broke a test and skipped one (%d tests).\n", all.Missed, all.Counted, all.MissedTests)
	}
	b.WriteString(header)
	b.WriteString(fresh)
	fmt.Fprintf(&b, "Goal: %d of %d counted changes, %d of %d in libraries or start-up code.\n",
		all.Counted, GoalCounted, s.Groups[1].Counted, GoalLibraryStartup)
	fmt.Fprintf(&b, "List: %d changes. Up to the last one tried, %d have no verdict: %s\nAfter it, %d more are not tried.\n\n", s.Listed,
		len(s.Unfinished), strings.Join(s.Unfinished, " "), s.NotTried)
	table(&b, s)
	b.WriteString(proof(results))
	lists(&b, results)
	b.WriteString(notCovered)
	return b.String()
}

// proof says from the logged runs whether every skipped test of every judged change was run.
func proof(results []Result) string {
	changes, ran, skipped, down := 0, 0, 0, 0
	var not []string
	for _, r := range results {
		if r.Status != Judged {
			continue
		}
		changes++
		n := r.SkippedRan()
		ran, skipped = ran+n, skipped+len(r.Skipped)
		if n != len(r.Skipped) || len(r.Skipped) != r.Tests-r.Chosen {
			not = append(not, r.Change.ID)
		}
		for _, a := range r.Runs {
			if a.NoServers && a.Run == "first" && slices.Contains(r.Skipped, a.Test) {
				down++
			}
		}
	}
	line := fmt.Sprintf("\nRuns logged in results.jsonl: %d of %d skipped tests of the %d judged changes were run with the change.\n", ran, skipped, changes)
	if len(not) > 0 {
		line += "NOT EVERY SKIPPED TEST HAS A LOGGED RUN: " + strings.Join(not, " ") + "\n"
	}
	if down > 0 {
		line += fmt.Sprintf("%d of these could not start because the servers did not come up with the change, and count as failed.\n", down)
	}
	return line
}

func table(b *strings.Builder, s Summary) {
	b.WriteString("group\tplanted\tchose everything\tno answer\tno compile\tbroke nothing\tnot judged\terrors\tbroke and skipped\twith a wrong skip\tsame by order 1\tby order 2\n")
	for _, g := range s.Groups {
		fmt.Fprintf(b, "%s\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\n", g.Name, g.Planted, g.All, g.NoAnswer,
			g.NoCompile, g.BrokeNothing, g.NotJudged, g.Errors, g.Counted, g.Missed, g.MissedA, g.MissedB)
	}
	b.WriteString(`
A change that chooses everything can not be a wrong skip and says nothing about one. It was not
run, so it is unknown whether it broke anything. The same holds for a change without an answer.
`)
	for _, g := range s.Groups[:2] {
		fmt.Fprintf(b, "%s: %d of %d counted changes had a wrong skip, so the true rate can still be up to %.1f%% for this mix of changes (95%%, one-sided).\n",
			g.Name, g.Missed, g.Counted, 100*g.Upper)
	}
	b.WriteString(`
The plan from the recordings of both orders decides. "By order 1" and "by order 2" are what one
order's recordings would have skipped of the broken tests that were found. Selected tests were
only run until one broke, so these two numbers can be too low.
`)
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
	names := func(tests []string) string { return strings.Join(tests, " ") }
	each("Wrong skips:", func(r Result) string {
		var out []string
		for _, m := range r.Missed() {
			out = append(out, m.Test)
		}
		return names(out)
	})
	each("Every change: verdict, tests chosen (both orders; order 1, order 2), broken tests found:", func(r Result) string {
		var broke []string
		for _, t := range r.Broken {
			broke = append(broke, t.Test)
		}
		down := ""
		if r.ServersDown {
			down = "the servers did not start with the change; "
		}
		ran := ""
		if r.Status == Judged || r.Status == NotJudged {
			ran = fmt.Sprintf("skipped tests run %d of %d; ", r.SkippedRan(), len(r.Skipped))
		}
		return fmt.Sprintf("%s, chosen %d of %d (%d, %d); %s%s%s", r.Status, r.Chosen, r.Tests, r.ChosenA, r.ChosenB, ran, down, names(broke))
	})
	each("Failed once with the change, then passed:", func(r Result) string { return names(r.Once) })
	each("Fails without the change too:", func(r Result) string { return names(r.WithoutToo) })
	each("Skipped tests that did not run:", func(r Result) string { return names(r.NotRun) })
	each("Why no verdict:", func(r Result) string {
		if !slices.Contains([]string{NotJudged, Failed, NoAnswer, NoCompile}, r.Status) {
			return ""
		}
		return tail(r.Error, 200)
	})
	each("Chose everything because of:", func(r Result) string {
		return tail(strings.Join(r.Plans.Both.Everything, "; "), 200)
	})
}

func tail(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > n {
		return s[len(s)-n:]
	}
	return s
}

// fresh stands next to the numbers: they only hold where tests do not share servers.
const fresh = `Every test run got fresh servers, Redis included, as in the recordings; the cluster stayed
the same one. A CI whose tests share servers can only skip all of them or none.

`

const notCovered = `
To read by hand: the settings declare that protobuf hashes its own program file
(internal/detrand). The hash decides about a space and the order of two fields in protobuf text.
A wrong skip whose test fails only over that (logs/ID/second-TEST.log) is caused by the
exception, and counts.

Not covered:
- Only the 55 tests of slice-list.tsv, on ARM. Not the other tests of Argo CD.
- No change of environment variables, of the build command, of tools or of the cluster.
- Data files only under testdata folders. Module files only in Go code and embedded files.
- A test that no planted bug broke says nothing about that test.
- The recordings are of one commit. Real commits change more than one place.
- A change that a test would only notice some of the time shows as "failed once" or not at all.
`
