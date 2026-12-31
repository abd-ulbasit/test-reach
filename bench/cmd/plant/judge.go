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

type judgeFlags struct {
	list, part     string
	limit, minutes int
	sabotage       bool
}

func judge(args []string) error {
	f := flag.NewFlagSet("judge", flag.ContinueOnError)
	c, recs, orders := machineFlags(f)
	var o judgeFlags
	f.StringVar(&o.list, "list", "", "folder that plant list wrote")
	f.StringVar(&o.part, "part", "1/1", "judge one share of the list, as 2/10")
	f.IntVar(&o.limit, "limit", 0, "at most so many changes, 0 for all")
	f.IntVar(&o.minutes, "minutes", 120, "start no change that would end after so many minutes")
	f.BoolVar(&o.sabotage, "sabotage", false, "plant a mistake: every plan skips every test")
	if err := f.Parse(args); err != nil {
		return err
	}
	end := time.Now().Add(time.Duration(o.minutes) * time.Minute)
	changes, err := share(o.list, o.part)
	if err != nil {
		return err
	}
	m, err := open(c, *recs, *orders)
	if err != nil {
		return err
	}
	j, err := prepare(m, c.Repo, c.Out, o.sabotage)
	if err != nil {
		return err
	}
	return judgeAll(j, changes, filepath.Join(c.Out, "results.jsonl"), o.limit, end)
}

func share(list, part string) ([]change.Change, error) {
	var i, n int
	if _, err := fmt.Sscanf(part, "%d/%d", &i, &n); err != nil || i < 1 || i > n {
		return nil, fmt.Errorf("-part %q is not like 2/10", part)
	}
	all, err := readList(list)
	if err != nil {
		return nil, err
	}
	var out []change.Change
	for k, c := range all {
		if k%n == i-1 { // the kinds are mixed all the way, so every part gets the mix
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

// prepare builds the unchanged version, checks that the plan can skip anything, and runs every
// test once. What fails there is left out and listed.
func prepare(m *argo.Machine, repo, out string, sabotage bool) (*plant.Judge, error) {
	names, err := tests(repo)
	if err != nil {
		return nil, err
	}
	if err := m.Base(); err != nil {
		return nil, err
	}
	if err := baseSkips(m, names, sabotage); err != nil {
		return nil, err
	}
	j := &plant.Judge{M: m, Limit: map[string]time.Duration{}, ConfirmSelected: 5, Sabotage: sabotage}
	var left []string
	var total time.Duration
	for _, t := range names {
		start := time.Now()
		if err := m.Restart(); err != nil {
			return nil, fmt.Errorf("the servers do not come up without any change: %w", err)
		}
		ready := time.Since(start)
		ok := m.Run(t, "base", 8*time.Minute)
		took := time.Since(start) - ready
		fmt.Printf("base %s %t: servers %.0f s, test %.0f s\n", t, ok, ready.Seconds(), took.Seconds())
		if !ok {
			left = append(left, t)
			continue
		}
		j.Tests = append(j.Tests, t)
		j.Limit[t] = max(90*time.Second, 4*took)
		total += ready + took
	}
	j.Pass = max(30*time.Minute, 2*total)
	text := fmt.Sprintf("tests: %d of %d pass without a change, %.0f s together\nleft out: %s\n",
		len(j.Tests), len(names), total.Seconds(), strings.Join(left, " "))
	if sabotage {
		text += "SABOTAGED: every plan was made to skip every test. This checks the judge, not the rule.\n"
	}
	if len(j.Tests) == 0 {
		return nil, fmt.Errorf("no test passes without a change")
	}
	return j, os.WriteFile(filepath.Join(out, "base.txt"), []byte(text), 0o644)
}

// judgeAll writes each result at once, so that a job that runs out of time loses nothing.
func judgeAll(j *plant.Judge, changes []change.Change, path string, limit int, end time.Time) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	longest := 25 * time.Minute
	for i, c := range changes {
		if limit > 0 && i == limit || time.Until(end) < longest {
			fmt.Printf("stopping after %d of %d changes of this part\n", i, len(changes))
			break
		}
		start := time.Now()
		r := j.Judge(c)
		longest = max(longest, time.Since(start))
		line, err := json.Marshal(r)
		if err != nil {
			return err
		}
		if _, err := f.Write(append(line, '\n')); err != nil {
			return err
		}
		fmt.Printf("%s %s %s: %s, selected %d of %d, %d broke, %d skipped and broken, %.0f s %v\n", c.ID, c.Kind, c.Where,
			r.Status, len(r.Selected), r.Tests, len(r.Broken), len(r.Wrong), time.Since(start).Seconds(), r.Seconds)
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
