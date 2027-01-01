// Replay asks, for each of the chosen commits of a study, which tests the rule would have run.
// The studies are Argo CD and etcd, see projects.go.
//
// It exists to answer three questions of the design with one set of recordings: how much test
// time could be skipped (stop rule 4), whether two recordings of the same tests agree (stop
// rule 2), and what makes tests run. If it were wrong, the decision to go on or to stop would be
// wrong, so it writes every single answer into a file and not only the sums.
//
// The recordings are of one version, and the commits are others, see fit.go. That is allowed in a
// study only.
package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"testreach/internal/record"
	"testreach/internal/rule"
	"testreach/internal/snap"
)

type commit struct{ sha, parent, kind, title string }

type study struct {
	a, b     []*record.Record // the two recordings
	othersA  []*record.Record // what the tests of other parts used, see others.go
	othersB  []*record.Record
	tests    []string
	config   *rule.Config
	seconds  map[string]float64        // without the recorder
	sums     *bufio.Writer             // one line for each commit
	answers  *bufio.Writer             // one line for each commit and test
	why      *bufio.Writer             // one line for each commit and difference
	snapshot map[string]*snap.Snapshot // the last two that were read
	recorded *snap.Snapshot            // the version that was recorded
	programs programs                  // of the project that is studied
	dir      string
	atOnce   int // how many questions about a commit are worked on side by side
}

func main() {
	project := flag.String("project", "argocd", "which study: argocd or etcd")
	commits := flag.String("commits", "study/argocd/commits.tsv", "the commits, newest first")
	snaps := flag.String("snaps", "", "folder with SHA.snap files; without it, only the two recordings are compared")
	recA := flag.String("a", "", "folder with the recordings of the first run, one folder per test")
	recB := flag.String("b", "", "folder with the recordings of the second run")
	config := flag.String("config", "study/argocd/settings.json", "settings of the rule")
	times := flag.String("times", "", "file with test and seconds without the recorder")
	atOnce := flag.Int("at-once", 1, "how many of the five questions about a commit are worked on side by side; each takes memory")
	recorded := flag.String("recorded", "", "the version that was recorded; default the newest of the commits")
	part := flag.String("part", "1/1", "which part of the commits")
	out := flag.String("o", "", "folder for the results")
	flag.Parse()
	if err := run(*project, *commits, *snaps, *recA, *recB, *config, *times, *recorded, *part, *out, *atOnce); err != nil {
		fmt.Fprintln(os.Stderr, "replay:", err)
		os.Exit(1)
	}
}

func run(project, commits, snaps, recA, recB, config, times, recorded, part, out string, atOnce int) error {
	list, err := readCommits(commits, part)
	if err != nil {
		return err
	}
	if recorded == "" {
		all, err := readCommits(commits, "1/1")
		if err != nil {
			return err
		}
		recorded = all[0].sha
	}
	s := &study{dir: snaps, atOnce: atOnce, snapshot: map[string]*snap.Snapshot{}, programs: projects[project]}
	if s.programs == nil {
		return fmt.Errorf("there is no study of %q", project)
	}
	if err := s.load(recA, recB, config, times); err != nil {
		return err
	}
	if err := s.programs.cover(s.tests); err != nil {
		return err
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	files := map[string]*os.File{}
	for _, name := range []string{"sums.tsv", "answers.tsv", "why.tsv", "agree.tsv", "alone.tsv"} {
		if files[name], err = os.Create(filepath.Join(out, name)); err != nil {
			return err
		}
	}
	if err := agree(s.a, s.b, files["agree.tsv"], files["alone.tsv"]); err != nil || snaps == "" {
		return err
	}
	s.a, s.b = append(s.a, s.othersA...), append(s.b, s.othersB...) // from here on the rule is asked
	if s.recorded, err = snap.Load(filepath.Join(snaps, recorded+".snap")); err != nil {
		return err
	}
	others := otherBuilds(s.recorded, slices.Concat(s.a, s.b))
	fmt.Printf("%d recorded programs are another build than in the snapshot of %s\n", len(others), recorded)
	for _, o := range others {
		fmt.Println("  " + o)
	}
	s.sums, s.answers, s.why = bufio.NewWriter(files["sums.tsv"]), bufio.NewWriter(files["answers.tsv"]), bufio.NewWriter(files["why.tsv"])
	fmt.Fprintln(s.sums, "sha\tkind\ttests\tskipped\tseconds\tskipped_s\tasis\tasis_s\tgocache\twholecache\tskipped_a\trefused_by_b\tskipped_b\trefused_by_a\teverything\tbest\tbest_s"+s.programs.column())
	fmt.Fprintln(s.answers, "sha\ttest\tboth\tasis\ta\tb\treasons\trow\twhat\trefusal_row\trefusal\tbest")
	fmt.Fprintln(s.why, "sha\ttests\trow\twhat\twhy_not")
	for _, c := range list {
		start := time.Now()
		if err := s.commit(c); err != nil {
			return fmt.Errorf("commit %s: %w", c.sha, err)
		}
		fmt.Printf("%s %s %.0f s\n", c.sha[:10], c.kind, time.Since(start).Seconds())
		for _, w := range []*bufio.Writer{s.sums, s.answers, s.why} {
			if err := w.Flush(); err != nil {
				return err
			}
		}
	}
	for _, f := range files {
		if err := f.Close(); err != nil {
			return err
		}
	}
	return nil
}

func (s *study) load(recA, recB, config, times string) (err error) {
	f, err := os.Open(config)
	if err != nil {
		return err
	}
	defer f.Close()
	if s.config, err = rule.ReadConfig(f); err != nil {
		return err
	}
	if s.seconds, err = readTimes(times); err != nil {
		return err
	}
	if s.a, s.othersA, err = s.recordings(recA); err != nil {
		return err
	}
	if s.b, s.othersB, err = s.recordings(recB); err != nil {
		return err
	}
	for name := range s.seconds {
		s.tests = append(s.tests, name)
	}
	return nil
}

func (s *study) commit(c commit) error {
	old, err := s.version(c.parent)
	if err != nil {
		return err
	}
	now, err := s.version(c.sha)
	if err != nil {
		return err
	}
	// Each form of the recordings is made when it is asked for, so that only atOnce of them are in
	// memory. The questions share the snapshots and the recordings, and change neither.
	both := slices.Concat(s.a, s.b)
	fitted := func(recs []*record.Record) []*record.Record { return fit(unwatched(recs, old, s.recorded), old) }
	var plans [5]*rule.Plan
	var failed [5]error
	var all sync.WaitGroup
	free := make(chan struct{}, max(1, s.atOnce))
	for i, q := range []struct {
		recordings int
		recs       func() []*record.Record
	}{
		{2, func() []*record.Record { return fitted(both) }},
		{2, func() []*record.Record { return unwatched(both, old, s.recorded) }},
		{1, func() []*record.Record { return fitted(s.a) }},
		{1, func() []*record.Record { return fitted(s.b) }},
		{2, func() []*record.Record { return fit(both, old) }},
	} {
		free <- struct{}{}
		all.Go(func() {
			defer func() { <-free }()
			plans[i], failed[i] = s.decide(old, now, q.recordings, q.recs())
		})
	}
	all.Wait()
	if err := errors.Join(failed[:]...); err != nil {
		return err
	}
	for _, main := range s.programs {
		if old.Programs[main] == nil || s.recorded.Programs[main] == nil {
			return fmt.Errorf("the snapshots do not have the program %s", main)
		}
	}
	same, whole := map[string]bool{}, false
	for prefix, main := range s.programs {
		var gos bool
		if gos, whole = caches(old, now, main); gos { // whole does not depend on main
			same[prefix] = true
		}
	}
	s.write(c, answers{both: plans[0], asIs: index(plans[1]), a: index(plans[2]), b: index(plans[3]), best: index(plans[4]), same: same, whole: whole})
	return nil
}

func (s *study) decide(old, now *snap.Snapshot, recordings int, recs []*record.Record) (*rule.Plan, error) {
	config := *s.config
	config.MinRecordings = recordings
	return rule.Decide(&rule.Input{Old: old, New: now, Records: recs, Config: &config, Tests: s.tests, OtherBuild: true})
}

// version reads a snapshot. Neighbouring commits share one, so the last two are kept.
func (s *study) version(sha string) (*snap.Snapshot, error) {
	if have := s.snapshot[sha]; have != nil {
		return have, nil
	}
	got, err := snap.Load(filepath.Join(s.dir, sha+".snap"))
	if err != nil {
		return nil, err
	}
	if len(s.snapshot) >= 2 {
		clear(s.snapshot)
	}
	s.snapshot[sha] = got
	return got, nil
}

func readCommits(path, part string) ([]commit, error) {
	n, of, ok := strings.Cut(part, "/")
	i, err := strconv.Atoi(n)
	parts, err2 := strconv.Atoi(of)
	if !ok || err != nil || err2 != nil || i < 1 || i > parts {
		return nil, fmt.Errorf("part %q is not like 1/4", part)
	}
	lines, err := readLines(path)
	if err != nil {
		return nil, err
	}
	var out []commit
	for k, l := range lines[1:] {
		f := strings.Split(l, "\t")
		if len(f) != 6 {
			return nil, fmt.Errorf("%s: %q does not have 6 fields", path, l)
		}
		if k*parts/(len(lines)-1) == i-1 { // neighbours stay together
			out = append(out, commit{sha: f[0], parent: f[1], kind: f[3], title: f[5]})
		}
	}
	return out, nil
}

func readTimes(path string) (map[string]float64, error) {
	lines, err := readLines(path)
	if err != nil {
		return nil, err
	}
	out := map[string]float64{}
	for _, l := range lines {
		name, s, _ := strings.Cut(l, "\t")
		v, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return nil, fmt.Errorf("%s: %q: %w", path, l, err)
		}
		out[name] = v
	}
	return out, nil
}

func readLines(path string) ([]string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return strings.Split(strings.TrimRight(string(b), "\n"), "\n"), nil
}
