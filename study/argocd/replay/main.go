// Replay asks, for each of the chosen Argo CD commits, which tests the rule would have run.
//
// It exists to answer three questions of the design with one set of recordings: how much test
// time could be skipped (stop rule 4), whether two recordings of the same tests agree (stop
// rule 2), and what makes tests run. If it were wrong, the decision to go on or to stop would be
// wrong, so it writes every single answer into a file and not only the sums.
//
// The recordings are of one version, and the commits are others. That is allowed in a study only.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"testreach/internal/record"
	"testreach/internal/rule"
	"testreach/internal/snap"
)

type commit struct{ sha, parent, kind, title string }

type study struct {
	a, b     []*record.Record // the two recordings
	tests    []string
	config   *rule.Config
	seconds  map[string]float64 // without the recorder
	sums     *bufio.Writer
	answers  *bufio.Writer
	snapshot map[string]*snap.Snapshot // the last two that were read
	dir      string
}

func main() {
	commits := flag.String("commits", "study/argocd/commits.tsv", "the commits, newest first")
	snaps := flag.String("snaps", "", "folder with SHA.snap files")
	recA := flag.String("a", "", "folder with the recordings of the first run, one folder per test")
	recB := flag.String("b", "", "folder with the recordings of the second run")
	config := flag.String("config", "study/argocd/settings.json", "settings of the rule")
	times := flag.String("times", "", "file with test and seconds without the recorder")
	part := flag.String("part", "1/1", "which part of the commits")
	out := flag.String("o", "", "folder for sums.tsv and answers.tsv")
	flag.Parse()
	if err := run(*commits, *snaps, *recA, *recB, *config, *times, *part, *out); err != nil {
		fmt.Fprintln(os.Stderr, "replay:", err)
		os.Exit(1)
	}
}

func run(commits, snaps, recA, recB, config, times, part, out string) error {
	list, err := readCommits(commits, part)
	if err != nil {
		return err
	}
	s := &study{dir: snaps, snapshot: map[string]*snap.Snapshot{}}
	if err := s.load(recA, recB, config, times); err != nil {
		return err
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	sums, err := os.Create(filepath.Join(out, "sums.tsv"))
	if err != nil {
		return err
	}
	answers, err := os.Create(filepath.Join(out, "answers.tsv"))
	if err != nil {
		return err
	}
	s.sums, s.answers = bufio.NewWriter(sums), bufio.NewWriter(answers)
	fmt.Fprintln(s.sums, "sha\tkind\ttests\tskipped\tseconds\tskipped_s\tskipped_a\trefused_by_b\tskipped_b\trefused_by_a\teverything")
	fmt.Fprintln(s.answers, "sha\ttest\tboth\ta\tb\treasons\trow\twhat")
	for _, c := range list {
		start := time.Now()
		if err := s.commit(c); err != nil {
			return fmt.Errorf("commit %s: %w", c.sha, err)
		}
		fmt.Printf("%s %s %.0f s\n", c.sha[:10], c.kind, time.Since(start).Seconds())
		if err := s.sums.Flush(); err != nil {
			return err
		}
	}
	if err := s.answers.Flush(); err != nil {
		return err
	}
	if err := sums.Close(); err != nil {
		return err
	}
	return answers.Close()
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
	if s.a, err = recordings(recA); err != nil {
		return err
	}
	if s.b, err = recordings(recB); err != nil {
		return err
	}
	if s.seconds, err = readTimes(times); err != nil {
		return err
	}
	for name := range s.seconds {
		s.tests = append(s.tests, name)
	}
	return nil
}

// recordings reads every test's recording under a folder. A test without a finished one is
// simply not there, and the rule then runs it.
func recordings(dir string) ([]*record.Record, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var dirs []string
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		path := filepath.Join(dir, e.Name())
		if _, err := os.Stat(filepath.Join(path, record.IncompleteFile)); err == nil {
			fmt.Printf("%s: the recording is not complete, the test runs\n", e.Name())
			continue
		}
		dirs = append(dirs, path)
	}
	return rule.LoadRecords(dirs)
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
	both, err := s.decide(old, now, 2, append(append([]*record.Record{}, s.a...), s.b...))
	if err != nil {
		return err
	}
	a, err := s.decide(old, now, 1, s.a)
	if err != nil {
		return err
	}
	b, err := s.decide(old, now, 1, s.b)
	if err != nil {
		return err
	}
	s.write(c, both, index(a), index(b))
	return nil
}

func (s *study) decide(old, now *snap.Snapshot, recordings int, recs []*record.Record) (*rule.Plan, error) {
	config := *s.config
	config.MinRecordings = recordings
	return rule.Decide(&rule.Input{Old: old, New: now, Records: recs, Config: &config, Tests: s.tests, OtherBuild: true})
}

func index(p *rule.Plan) map[string]bool {
	runs := map[string]bool{}
	for _, d := range p.Tests {
		runs[d.Test] = d.Run
	}
	return runs
}

// tally counts what one commit skips.
type tally struct {
	tests, skipped int
	seconds, saved float64
	a, refusedByB  int
	b, refusedByA  int
}

func (s *study) write(c commit, both *rule.Plan, a, b map[string]bool) {
	var t tally
	for _, d := range both.Tests {
		seconds, known := s.seconds[d.Test]
		if !known {
			continue // it does not pass without the recorder either
		}
		t.tests, t.seconds = t.tests+1, t.seconds+seconds
		if !d.Run {
			t.skipped, t.saved = t.skipped+1, t.saved+seconds
		}
		if !a[d.Test] {
			t.a++
			if b[d.Test] {
				t.refusedByB++
			}
		}
		if !b[d.Test] {
			t.b++
			if a[d.Test] {
				t.refusedByA++
			}
		}
		row, what := "", ""
		if len(d.Reasons) > 0 {
			row, what = string(d.Reasons[0].Row), d.Reasons[0].What
		}
		fmt.Fprintf(s.answers, "%s\t%s\t%s\t%s\t%s\t%d\t%s\t%s\n", c.sha[:10], d.Test, word(d.Run), word(a[d.Test]), word(b[d.Test]), len(d.Reasons), row, oneLine(what))
	}
	fmt.Fprintf(s.sums, "%s\t%s\t%d\t%d\t%.1f\t%.1f\t%d\t%d\t%d\t%d\t%s\n", c.sha[:10], c.kind, t.tests, t.skipped, t.seconds, t.saved,
		t.a, t.refusedByB, t.b, t.refusedByA, oneLine(strings.Join(both.Everything, "; ")))
}

func word(run bool) string {
	if run {
		return "run"
	}
	return "skip"
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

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
