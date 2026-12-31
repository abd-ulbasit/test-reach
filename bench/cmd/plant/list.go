package main

import (
	"errors"
	"flag"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"testreach/bench/internal/argo"
	"testreach/bench/internal/change"
	"testreach/bench/internal/gen"
	"testreach/bench/internal/plant"
	"testreach/bench/internal/reach"
)

func list(args []string) error {
	f := flag.NewFlagSet("list", flag.ContinueOnError)
	c, recs, orders := machineFlags(f)
	round := f.Int("round", 1, "round number, part of the seed")
	n := f.Int("n", 300, "changes in the list")
	sabotage := f.Bool("sabotage", false, "a trial of the judge: go on when the plan runs every test for no change")
	if err := f.Parse(args); err != nil {
		return err
	}
	m, err := open(c, *recs, *orders)
	if err != nil {
		return err
	}
	if err := m.Base(); err != nil {
		return err
	}
	names, err := tests(c.Repo)
	if err != nil {
		return err
	}
	if err := baseSkips(m, names, *sabotage); err != nil {
		return err
	}
	if err := rebuilds(m, c.Root, names); err != nil {
		return fmt.Errorf("self check: %w", err)
	}
	return writeList(*c, *round, *n)
}

// baseSkips stops a run that would be worthless: a rule that runs everything for no change at
// all can not skip a broken test either. A sabotaged run goes on: it skips everything anyway,
// to check the judge.
func baseSkips(m *argo.Machine, names []string, sabotage bool) error {
	p, err := m.Plan(names)
	if err != nil {
		return err
	}
	selected := 0
	for _, t := range names {
		if p.Both.Selected[t] {
			selected++
		}
	}
	fmt.Printf("no change: the plan runs %d of %d tests\n", selected, len(names))
	if selected == len(names) {
		fmt.Printf("why: %s %v\n%s", p.Both.NoAnswer, p.Both.Everything, reasons(p.Both.Reasons))
		if sabotage {
			return nil
		}
		return fmt.Errorf("the plan runs every test for no change: %s %v", p.Both.NoAnswer, p.Both.Everything)
	}
	return nil
}

// reasons lists each reason once with the number of tests it makes run.
func reasons(of map[string][]string) string {
	n := map[string]int{}
	for _, list := range of {
		for _, why := range list {
			n[why]++
		}
	}
	lines := slices.Sorted(maps.Keys(n))
	for i, why := range lines {
		lines[i] = fmt.Sprintf("  %d tests: %s\n", n[why], why)
	}
	return strings.Join(lines, "")
}

// rebuilds plants a new file and then an edit in a library of the module cache, and checks
// that the server program changes and changes back. Go takes module folders as never changing
// in places; if it did here, every planted library bug would be a test of nothing.
func rebuilds(m *argo.Machine, root string, names []string) error {
	cmd := exec.Command("go", "list", "-f", "{{.Dir}}", "github.com/sirupsen/logrus")
	cmd.Dir = filepath.Join(root, "argo-cd")
	out, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("find the library: %w", err)
	}
	dir, err := filepath.Rel(root, strings.TrimSpace(string(out)))
	if err != nil || !strings.HasPrefix(dir, "gomod"+string(filepath.Separator)) {
		return fmt.Errorf("the library is in %q, not in the module cache under %s", out, root)
	}
	code := "func init() { println(\"zz-selfcheck\") }\n"
	edits := []change.Edit{
		{Op: change.Write, Path: dir + "/zz_selfcheck.go", New: "package logrus\n\n" + code},
		{Op: change.Append, Path: dir + "/logger.go", New: "\n" + code},
	}
	before, err := m.Hash()
	if err != nil {
		return err
	}
	for i, e := range edits {
		err := oneRebuild(m, change.Change{ID: fmt.Sprintf("selfcheck-%d", i), Edits: []change.Edit{e}}, before, names, i == 0)
		if err != nil {
			return errors.Join(fmt.Errorf("%s %s: %w", e.Op, e.Path, err), m.Undo())
		}
	}
	return nil
}

func oneRebuild(m *argo.Machine, c change.Change, before string, names []string, plan bool) error {
	if err := m.Apply(c); err != nil {
		return err
	}
	if err := m.Build(); err != nil {
		return err
	}
	planted, err := m.Hash()
	if err != nil {
		return err
	}
	if planted == before {
		return errors.New("the program did not change")
	}
	if plan {
		p, err := m.Plan(names)
		if err != nil {
			return err
		}
		if count := len(p.Both.Reasons); count == 0 && len(p.Both.Everything) == 0 && p.Both.NoAnswer == "" {
			return errors.New("the plan gives no test a reason for a new init in a library of every server")
		}
		fmt.Println("new init() in a library: the plan gives a reason for", len(p.Both.Reasons), "tests")
	}
	if err := m.Undo(); err != nil {
		return err
	}
	if err := m.Build(); err != nil {
		return err
	}
	after, err := m.Hash()
	if err != nil {
		return err
	}
	if after != before {
		return errors.New("the program is not the same again after undo")
	}
	fmt.Printf("%s: the program changed and changed back\n", c.ID)
	return nil
}

// writeList makes the changes and keeps them for all parts.
func writeList(c argo.Config, round, n int) error {
	usage, err := usage(c)
	if err != nil {
		return err
	}
	v, err := gen.Seed(c.Repo, round, []string{filepath.Join(c.Repo, "study", "argocd", "settings.json")})
	if err != nil {
		return err
	}
	fmt.Printf("seed %d: %d functions and %d data files used by some tests and not all\n", v.Seed, len(usage.Funcs), len(usage.Files))
	changes, usedUp, err := gen.Generate(gen.Config{Project: "argocd", Tree: c.Root, Dir: "argo-cd",
		Patterns: []string{"./cmd", "./test/e2e"}, TestPackages: []string{"github.com/argoproj/argo-cd/v3/test/e2e"},
		Usage: usage, Seed: v.Seed, OnlyUsed: true}, n)
	if err != nil {
		return err
	}
	header := fmt.Sprintf("seed: %d (round %d)\ntool: %s\nbenchmark: %s\nchanges in the list: %d\nkinds with nothing left to change: %s\n",
		v.Seed, round, v.Tool, v.Bench, len(changes), strings.Join(usedUp, ", "))
	if err := writeJSON(filepath.Join(c.Out, "changes.json"), changes); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(c.Out, "header.txt"), []byte(header), 0o644)
}

// usage reads, for every test, what it used in either order.
func usage(c argo.Config) (reach.Usage, error) {
	first, err := argo.Recordings(c.Recs[0])
	if err != nil {
		return reach.Usage{}, err
	}
	var each []reach.Usage
	for _, dir := range first {
		dirs := []string{dir}
		other := filepath.Join(c.Recs[1], filepath.Base(dir))
		if _, err := os.Stat(other); err == nil {
			dirs = append(dirs, other)
		}
		u, err := reach.ReadUsage(c.Root, dirs...)
		if err != nil {
			return reach.Usage{}, fmt.Errorf("read what %s used: %w", filepath.Base(dir), err)
		}
		each = append(each, u)
	}
	u := plant.Partial(each)
	if len(u.Funcs) == 0 {
		return u, errors.New("the recordings show no function that only some tests entered")
	}
	return u, nil
}
