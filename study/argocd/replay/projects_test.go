package main

import (
	"bufio"
	"bytes"
	"fmt"
	"strings"
	"testing"

	"testreach/internal/rule"
)

func TestEveryTestNeedsAKnownProgram(t *testing.T) {
	if err := projects["etcd"].cover([]string{"e2e/TestA", "common/TestB"}); err != nil {
		t.Error(err)
	}
	if err := projects["argocd"].cover([]string{"TestA"}); err != nil {
		t.Error(err)
	}
	for _, bad := range []struct{ project, test string }{{"etcd", "TestA"}, {"etcd", "integration/TestA"}, {"argocd", "e2e/TestA"}} {
		if err := projects[bad.project].cover([]string{bad.test}); err == nil {
			t.Errorf("%s accepted %q", bad.project, bad.test)
		}
	}
}

func TestGoCacheByTestProgram(t *testing.T) {
	var sums, each, why bytes.Buffer
	s := &study{sums: bufio.NewWriter(&sums), answers: bufio.NewWriter(&each), why: bufio.NewWriter(&why), programs: projects["etcd"],
		seconds: map[string]float64{"common/T": 10, "e2e/T": 30}}
	run := rule.Decision{Run: true}
	one := rule.Decision{}
	plan := &rule.Plan{Tests: []rule.Decision{{Test: "common/T", Run: true}, {Test: "e2e/T"}}}
	all := map[string]rule.Decision{"common/T": run, "e2e/T": one}
	s.write(commit{sha: "0123456789abcdef", kind: "code"}, answers{both: plan, asIs: all, a: all, b: all, best: all, same: map[string]bool{"common": true}})
	s.sums.Flush()
	// Go's cache keeps the 10 seconds of the common test, and the word says that not all is kept.
	if got, want := sums.String(), "0123456789\tcode\t2\t1\t40.0\t30.0\t1\t30.0\trun\trun\t1\t0\t1\t0\t\t1\t30.0\t10.0\n"; got != want {
		t.Errorf("sums\n%q, want\n%q", got, want)
	}
}

func TestPartsCoverEveryCommitOfEtcdOnce(t *testing.T) {
	seen := map[string]bool{}
	for i := 1; i <= 6; i++ {
		list, err := readCommits("../../etcd/commits.tsv", fmt.Sprintf("%d/6", i))
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range list {
			if seen[c.sha] || len(c.sha) != 40 || len(c.parent) != 40 || !strings.Contains("code library code+library other", c.kind) {
				t.Errorf("commit %+v", c)
			}
			seen[c.sha] = true
		}
	}
	if len(seen) != 60 {
		t.Errorf("%d commits, want 60", len(seen))
	}
}
