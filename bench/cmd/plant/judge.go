package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"testreach/bench/internal/argo"
	"testreach/bench/internal/change"
	"testreach/bench/internal/plant"
)

// grace is how long the change at work may go on after the last start. The longest one measured
// took 21 minutes; one that makes many tests run into their time limit takes far longer.
const grace = 150 * time.Minute

type judgeFlags struct {
	list, part, earlier string
	limit, minutes      int
	sabotage            string
}

func judge(args []string) error {
	f := flag.NewFlagSet("judge", flag.ContinueOnError)
	c, recs, orders := machineFlags(f)
	var o judgeFlags
	f.StringVar(&o.list, "list", "", "folder with the committed changes.json")
	f.StringVar(&o.part, "part", "1/1", "judge share 2 of 8 of what is left, as 2/8")
	f.StringVar(&o.earlier, "earlier", "", "folder with the results of earlier jobs: their changes are done")
	f.IntVar(&o.limit, "limit", 0, "at most so many changes, 0 for all")
	f.IntVar(&o.minutes, "minutes", 75, "start no change after so many minutes; the one at work is finished")
	f.StringVar(&o.sabotage, "sabotage", "", "change:test, a test to take out of the chosen ones; only on a list for trials")
	if err := f.Parse(args); err != nil {
		return err
	}
	sabotage, err := plant.ParseSabotage(o.sabotage)
	if err != nil {
		return err
	}
	header, err := os.ReadFile(filepath.Join(o.list, "header.txt"))
	if err != nil {
		return err
	}
	if err := plant.Refuse(string(header), sabotage != (plant.Sabotage{})); err != nil {
		return err
	}
	end := time.Now().Add(time.Duration(o.minutes) * time.Minute)
	changes, err := share(o.list, o.part, o.earlier)
	if err != nil {
		return err
	}
	m, err := open(c, *recs, *orders)
	if err != nil {
		return err
	}
	j, err := prepare(m, c.Repo, c.Out, sabotage)
	if err != nil {
		return err
	}
	// Only a change that takes far longer than any measured one is cut off, and is then not judged.
	j.Over = func() bool { return time.Now().After(end.Add(grace)) }
	return judgeAll(j, changes, c.Out, o.limit, end)
}

// share is every n-th change of the list, without those that have a verdict from an earlier job.
// A change is always in the same share, whatever earlier jobs there were. So a share can be started
// again while the others run, and all jobs work forward through the list together.
func share(list, part, earlier string) ([]change.Change, error) {
	var i, n int
	if _, err := fmt.Sscanf(part, "%d/%d", &i, &n); err != nil || i < 1 || i > n {
		return nil, fmt.Errorf("-part %q is not like 2/4", part)
	}
	all, err := readList(list)
	if err != nil {
		return nil, err
	}
	done := map[string]bool{}
	if earlier != "" {
		results, err := readAll(earlier)
		if err != nil {
			return nil, err
		}
		for _, r := range plant.Settle(results) {
			done[r.Change.ID] = r.Status != plant.NotJudged && r.Status != plant.Failed || r.Counted()
		}
	}
	var out []change.Change
	for k, c := range all {
		if k%n == i-1 && !done[c.ID] {
			out = append(out, c)
		}
	}
	return out, nil
}

func readList(dir string) (out []change.Change, err error) {
	data, err := os.ReadFile(filepath.Join(dir, "changes.json"))
	if err != nil {
		return nil, fmt.Errorf("read the list of changes: %w", err)
	}
	return out, json.Unmarshal(data, &out)
}

// prepare builds the unchanged version and checks that the plan can skip anything. The tests
// are not run without a change here: every broken test is run without it anyway.
func prepare(m *argo.Machine, repo, out string, sabotage plant.Sabotage) (*plant.Judge, error) {
	names, err := tests(repo)
	if err != nil {
		return nil, err
	}
	limits, err := limits(filepath.Join(repo, "results", "argocd", "times-slice.tsv"), names)
	if err != nil {
		return nil, err
	}
	if err := m.Base(); err != nil {
		return nil, err
	}
	if err := baseSkips(m, names); err != nil {
		return nil, err
	}
	if err := m.Restart(); err != nil {
		return nil, fmt.Errorf("the servers do not come up without any change: %w", err)
	}
	text := fmt.Sprintf("job: recordings of run %s, code %s\n", os.Getenv("RECORDINGS"), os.Getenv("GITHUB_SHA"))
	if sabotage != (plant.Sabotage{}) {
		text += "SABOTAGED job: " + sabotage.String() + ". This checks the judge, not the rule.\n"
	}
	if err := os.WriteFile(filepath.Join(out, "base.txt"), []byte(text), 0o644); err != nil {
		return nil, err
	}
	return &plant.Judge{M: m, Tests: names, Limit: limits, Sabotage: sabotage}, nil
}

// limits give each test four times what it took without the recorder, and at least 90 s.
func limits(path string, names []string) (map[string]time.Duration, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read the times of the tests: %w", err)
	}
	out := map[string]time.Duration{}
	for _, name := range names {
		out[name] = 90 * time.Second
	}
	for _, line := range strings.Split(string(data), "\n") {
		name, seconds, _ := strings.Cut(line, "\t")
		if d, err := time.ParseDuration(seconds + "s"); err == nil && out[name] != 0 {
			out[name] = max(out[name], 4*d)
		}
	}
	return out, nil
}

// judgeAll writes each result at once, so that a job that is cut off loses only the change it
// was at, and names what it did not finish.
func judgeAll(j *plant.Judge, changes []change.Change, out string, limit int, end time.Time) error {
	f, err := os.Create(filepath.Join(out, "results.jsonl"))
	if err != nil {
		return err
	}
	defer f.Close()
	var unfinished []string
	for i, c := range changes {
		if limit > 0 && i >= limit || time.Now().After(end) {
			for _, rest := range changes[i:] {
				unfinished = append(unfinished, rest.ID)
			}
			break
		}
		fmt.Println("starting", c.ID)
		start := time.Now()
		r := j.Judge(c)
		line, err := json.Marshal(r)
		if err != nil {
			return err
		}
		if _, err := f.Write(append(line, '\n')); err != nil {
			return err
		}
		if r.Status == plant.NotJudged || r.Status == plant.Failed {
			unfinished = append(unfinished, c.ID)
		}
		for _, m := range r.Missed() {
			fmt.Println("WRONG SKIP", c.ID, m.Test)
		}
		fmt.Printf("%s %s %s: %s, chosen %d of %d, %d broken found, %.0f s %v\n", c.ID, c.Kind, c.Where,
			r.Status, r.Chosen, r.Tests, len(r.Broken), time.Since(start).Seconds(), r.Seconds)
	}
	fmt.Println("not finished by this job:", strings.Join(unfinished, " "))
	if err := os.WriteFile(filepath.Join(out, "unfinished.txt"), []byte(strings.Join(unfinished, "\n")+"\n"), 0o644); err != nil {
		return err
	}
	return f.Close()
}

func writeJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", " ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}
