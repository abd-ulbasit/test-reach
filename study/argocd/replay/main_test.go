package main

import (
	"bufio"
	"bytes"
	"fmt"
	"testing"

	"testreach/internal/rule"
)

func TestSums(t *testing.T) {
	var sums, each, why bytes.Buffer
	s := &study{sums: bufio.NewWriter(&sums), answers: bufio.NewWriter(&each), why: bufio.NewWriter(&why), seconds: map[string]float64{"T1": 10, "T2": 20, "T3": 30, "T4": 40}, programs: projects["argocd"]}
	runs := func(tests ...string) map[string]rule.Decision {
		out := map[string]rule.Decision{}
		for _, name := range tests {
			out[name] = rule.Decision{Test: name, Run: true, Reasons: []rule.Reason{{Row: rule.RowEnv, What: "of " + name}}}
		}
		return out
	}
	both := &rule.Plan{Accounted: []rule.Difference{{Row: rule.RowFunc, What: "d", Tests: 7}}, Tests: []rule.Decision{
		{Test: "T1"},
		{Test: "T2", Run: true, Reasons: []rule.Reason{{Row: rule.RowFunc, What: "a\tb"}, {Row: rule.RowData, What: "c"}}},
		{Test: "T3", Run: true, Reasons: []rule.Reason{{Row: rule.RowFunc, What: "d"}}},
		{Test: "T4"},
		{Test: "Broken"}, // no time: it does not pass normally, so it counts nowhere
	}}
	a := runs("T2")                // the first recording alone skips T1, T3, T4
	b := runs("T2", "T3")          // the second one refuses T3
	asIs := runs("T1", "T2", "T3") // unfitted, only T4 is skipped
	s.write(commit{sha: "0123456789abcdef", kind: "code"}, answers{both: both, asIs: asIs, a: a, b: b, best: runs("T1"), same: map[string]bool{"": true}})
	s.sums.Flush()
	s.answers.Flush()
	s.why.Flush()
	if got, want := sums.String(), "0123456789\tcode\t4\t2\t100.0\t50.0\t1\t40.0\tskip\trun\t3\t1\t2\t0\t\t3\t90.0\n"; got != want {
		t.Errorf("sums\n%q, want\n%q", got, want)
	}
	for _, want := range []string{"0123456789\tT2\trun\trun\trun\trun\t2\tfunction\ta b\t\t\tskip\n", "0123456789\tT3\trun\trun\tskip\trun\t1\tfunction\td\tenvironment\tof T3\tskip\n"} {
		if !bytes.Contains(each.Bytes(), []byte(want)) || bytes.Contains(each.Bytes(), []byte("Broken")) {
			t.Errorf("want %q in\n%s", want, each.String())
		}
	}
	if want := "0123456789\t1\tfunction\td\t\n"; why.String() != want {
		t.Errorf("why %q, want %q", why.String(), want)
	}
}

// The two sets are 200 different commits, and each part of a replay takes its own share of one.
func TestPartsCoverEveryCommitOnce(t *testing.T) {
	seen := map[string]int{}
	for k, set := range []string{"../commits.tsv", "../commits-2.tsv"} {
		for i := 1; i <= 7; i++ {
			list, err := readCommits(set, fmt.Sprintf("%d/7", i))
			if err != nil {
				t.Fatal(err)
			}
			for _, c := range list {
				seen[c.sha]++
				if len(c.sha) != 40 || len(c.parent) != 40 {
					t.Errorf("commit %+v", c)
				}
			}
		}
		if want := 100 * (k + 1); len(seen) != want {
			t.Errorf("%d commits after %s, want %d", len(seen), set, want)
		}
	}
	for sha, n := range seen {
		if n != 1 {
			t.Errorf("%s is there %d times", sha, n)
		}
	}
}
