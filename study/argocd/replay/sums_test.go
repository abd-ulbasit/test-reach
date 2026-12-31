package main

import (
	"bufio"
	"bytes"
	"io"
	"strings"
	"testing"

	"testreach/internal/rule"
)

// line gives the fields of the sums line for one commit, by column.
func line(q answers) []string {
	var sums bytes.Buffer
	s := &study{sums: bufio.NewWriter(&sums), answers: bufio.NewWriter(io.Discard), why: bufio.NewWriter(io.Discard),
		seconds: map[string]float64{"T1": 1, "T2": 2, "T3": 4}, programs: projects["argocd"]}
	s.write(commit{sha: "0123456789abcdef", kind: "code"}, q)
	s.sums.Flush()
	return strings.Split(strings.TrimSuffix(sums.String(), "\n"), "\t")
}

// For: one of the counts counting what runs instead of what is skipped, one of the two refusals
// counted for the other, and a yes turned into a no for the two caches. One test of three runs,
// and the three have different times, so no wrong count gives the right number.
func TestEachCountAlone(t *testing.T) {
	plan := func(run ...string) map[string]rule.Decision {
		out := map[string]rule.Decision{}
		for _, n := range run {
			out[n] = rule.Decision{Test: n, Run: true}
		}
		return out
	}
	q := answers{
		both: &rule.Plan{Everything: []string{"x", "y"}, Tests: []rule.Decision{{Test: "T1", Run: true}, {Test: "T2"}, {Test: "T3"}}},
		asIs: plan("T2"), best: plan("T3"),
		a: plan("T2", "T3"), // skips T1, which b runs
		b: plan("T1"),       // skips T2 and T3, which a runs
	}
	// sha kind tests skipped seconds skipped_s asis asis_s gocache wholecache skipped_a
	// refused_by_b skipped_b refused_by_a everything best best_s
	want := "0123456789|code|3|2|7.0|6.0|2|5.0|run|run|1|1|2|2|x; y|2|3.0"
	if got := strings.Join(line(q), "|"); got != want {
		t.Errorf("sums\n%s\nwant\n%s", got, want)
	}
	q.same, q.whole = nil, true
	if got := line(q); got[8] != "run" || got[9] != "skip" {
		t.Errorf("caches %s %s, want run skip", got[8], got[9])
	}
}
