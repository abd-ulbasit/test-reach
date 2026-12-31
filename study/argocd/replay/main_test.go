package main

import (
	"bufio"
	"bytes"
	"fmt"
	"testing"

	"testreach/internal/rule"
)

func TestSums(t *testing.T) {
	var sums, each bytes.Buffer
	s := &study{sums: bufio.NewWriter(&sums), answers: bufio.NewWriter(&each), seconds: map[string]float64{"T1": 10, "T2": 20, "T3": 30, "T4": 40}}
	both := &rule.Plan{Tests: []rule.Decision{
		{Test: "T1"},
		{Test: "T2", Run: true, Reasons: []rule.Reason{{Row: rule.RowFunc, What: "a\tb"}, {Row: rule.RowData, What: "c"}}},
		{Test: "T3", Run: true, Reasons: []rule.Reason{{Row: rule.RowFunc, What: "d"}}},
		{Test: "T4"},
		{Test: "Broken"}, // no time: it does not pass normally, so it counts nowhere
	}}
	a := map[string]bool{"T2": true}                            // the first recording alone skips T1, T3, T4
	b := map[string]bool{"T2": true, "T3": true}                // the second one refuses T3
	asIs := map[string]bool{"T1": true, "T2": true, "T3": true} // unfitted, only T4 is skipped
	s.write(commit{sha: "0123456789abcdef", kind: "code"}, answers{both: both, asIs: asIs, a: a, b: b, gos: true})
	s.sums.Flush()
	s.answers.Flush()
	if got, want := sums.String(), "0123456789\tcode\t4\t2\t100.0\t50.0\t1\t40.0\tskip\trun\t3\t1\t2\t0\t\n"; got != want {
		t.Errorf("sums\n%q, want\n%q", got, want)
	}
	if want := "0123456789\tT2\trun\trun\trun\trun\t2\tfunction\ta b\n"; !bytes.Contains(each.Bytes(), []byte(want)) || bytes.Contains(each.Bytes(), []byte("Broken")) {
		t.Errorf("answers:\n%s", each.String())
	}
}

func TestPartsCoverEveryCommitOnce(t *testing.T) {
	seen := map[string]int{}
	for i := 1; i <= 7; i++ {
		list, err := readCommits("../commits.tsv", fmt.Sprintf("%d/7", i))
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
	if len(seen) != 100 {
		t.Errorf("%d commits, want 100", len(seen))
	}
	for sha, n := range seen {
		if n != 1 {
			t.Errorf("%s is in %d parts", sha, n)
		}
	}
}
