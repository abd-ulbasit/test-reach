package run

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"

	"testreach/bench/internal/change"
	"testreach/bench/internal/drive"
)

// judge handles one change from apply to undo. Whatever goes wrong becomes a result with the
// status "error": it is reported, never counted as a success.
func (s *slot) judge(c change.Change) Result {
	begin := time.Now()
	r := Result{Change: c, Status: "ok"}
	raw := filepath.Join(s.cfg.Out, "raw", c.ID)
	err := s.judgeIn(raw, c, &r)
	if err != nil {
		r.Status, r.Error = "error", err.Error()
	}
	r.Millis = time.Since(begin).Milliseconds()
	return r
}

func (s *slot) judgeIn(raw string, c change.Change, r *Result) (err error) {
	if err := os.MkdirAll(raw, 0o755); err != nil {
		return err
	}
	if err := writeJSON(filepath.Join(raw, "change.json"), c); err != nil {
		return err
	}
	undo, err := change.Apply(s.tree, c.Edits)
	if err != nil {
		return err
	}
	defer func() {
		undoErr := undo()
		repaired, syncErr := change.Sync(s.cfg.Project.Source, s.tree)
		r.Repaired = repaired
		for _, e := range []error{undoErr, syncErr} {
			if err == nil && e != nil {
				err = fmt.Errorf("undo the change: %w", e)
			}
		}
	}()
	bin := s.path("bin", "new")
	if buildErr := s.cfg.Project.Build(s.tree, bin, c); buildErr != nil {
		r.Status, r.Error = "nocompile", buildErr.Error()
		return nil
	}
	return s.compare(raw, bin, c, r)
}

// compare asks for the plan, then finds out what really breaks.
func (s *slot) compare(raw, bin string, c change.Change, r *Result) error {
	tool := s.cfg.Tool
	if s.cfg.Fake {
		tool.Env = append(slices.Clone(tool.Env), "REACH_FAKE_CHANGE="+filepath.Join(raw, "change.json"))
	}
	snapshot := filepath.Join(raw, "new.snap")
	defer os.Remove(snapshot) // snapshots are large; the plans are kept
	if err := s.snap(snapshot, c); err != nil {
		return err
	}
	plan, planJSON, err := tool.Plan(s.path("old.snap"), snapshot, s.recordings(), "")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(raw, "plan.json"), planJSON, 0o644); err != nil {
		return err
	}
	if err := s.truth(raw, bin, c, r); err != nil {
		return err
	}
	selected := plan.Selected()
	if len(plan.Everything) > 0 && len(selected) != len(plan.Tests) {
		return fmt.Errorf("the plan says everything runs (%v) but skips tests", plan.Everything)
	}
	r.Everything = plan.Everything
	for name := range selected {
		r.Selected = append(r.Selected, name)
	}
	slices.Sort(r.Selected)
	r.Missed = missing(r.Failed, selected)
	r.MissedUnconfirmed = missing(r.Unconfirmed, selected)
	if err := s.reduced(raw, bin, c, selected, r); err != nil {
		return err
	}
	return s.teeth(raw, snapshot, r, func(row string) (map[string]bool, []byte, error) {
		p, out, err := tool.Plan(s.path("old.snap"), snapshot, s.recordings(), row)
		if err != nil {
			return nil, nil, err
		}
		return p.Selected(), out, nil
	})
}

// reduced runs only the selected tests, on shared servers and in the same order, as a user of
// the plan would. A selected test that fails in the full run can pass there, because a skipped
// test no longer leaves behind what made it fail: then the skip hid the failure.
func (s *slot) reduced(raw, bin string, c change.Change, selected map[string]bool, r *Result) error {
	var suspects []string
	for _, f := range r.Failed {
		if selected[f] {
			suspects = append(suspects, f)
		}
	}
	if len(s.cfg.Project.Servers(s.tree, bin)) == 0 || len(suspects) == 0 || len(r.Selected) >= r.Tests {
		return nil
	}
	all, err := s.tests(bin)
	if err != nil {
		return err
	}
	tests := slices.DeleteFunc(all, func(t drive.Test) bool { return !selected[t.Name] })
	r.Reduced = true
	for _, name := range []string{"reduced1", "reduced2"} {
		results, err := s.run(raw, name, bin, tests, c)
		if err != nil {
			return err
		}
		failed := failures(results) // a suspect that fails in either run was not hidden
		suspects = slices.DeleteFunc(suspects, func(t string) bool { return slices.Contains(failed, t) })
	}
	r.Hidden = suspects
	return nil
}

// teeth asks again with each line of the rule switched off. Only a change that broke a test
// can show that a line matters.
func (s *slot) teeth(raw, snapshot string, r *Result, plan func(row string) (map[string]bool, []byte, error)) error {
	if len(r.Failed) == 0 {
		return nil
	}
	r.Without = map[string][]string{}
	for _, row := range s.cfg.Rows {
		selected, out, err := plan(row)
		if err != nil {
			return err
		}
		if m := missing(r.Failed, selected); len(m) > 0 {
			r.Without[row] = m
			if err := os.WriteFile(filepath.Join(raw, "plan-without-"+row+".json"), out, 0o644); err != nil {
				return err
			}
		}
	}
	return nil
}

func missing(failed []string, selected map[string]bool) []string {
	var out []string
	for _, f := range failed {
		if !selected[f] {
			out = append(out, f)
		}
	}
	return out
}

// tests lists the tests of the built version. A test program that dies before it can list, as
// after a panic at start-up, gets the tests of the base, which then fail.
func (s *slot) tests(bin string) ([]drive.Test, error) {
	tests, err := s.cfg.Project.List(s.tree, bin)
	if err == nil {
		return tests, nil
	}
	for _, t := range s.baseTests {
		t.Bin = filepath.Join(bin, filepath.Base(t.Bin))
		tests = append(tests, t)
	}
	return tests, nil
}

// truth runs every test, and once more if any failed. A failure counts when it happens twice.
func (s *slot) truth(raw, bin string, c change.Change, r *Result) error {
	tests, err := s.tests(bin)
	if err != nil {
		return err
	}
	first, err := s.run(raw, "run1", bin, tests, c)
	if err != nil {
		return err
	}
	r.Tests = len(tests)
	r.Failed = failures(first)
	if len(r.Failed) == 0 {
		return nil
	}
	second, err := s.run(raw, "run2", bin, tests, c)
	if err != nil {
		return err
	}
	again := failures(second)
	r.Failed, r.Unconfirmed = both(failures(first), again)
	r.Outputs = map[string]string{}
	for name, out := range outputs(second) {
		r.Outputs[name] = out
	}
	return nil
}

func (s *slot) run(raw, name, bin string, tests []drive.Test, c change.Change) ([]drive.Result, error) {
	results, err := s.execute(s.path(name), bin, tests, c)
	if err != nil {
		return nil, err
	}
	return results, writeJSON(filepath.Join(raw, name+".json"), results)
}

// both splits two lists of failures into those in both and those in one only.
func both(a, b []string) (confirmed, once []string) {
	for _, x := range a {
		if slices.Contains(b, x) {
			confirmed = append(confirmed, x)
		} else {
			once = append(once, x)
		}
	}
	for _, x := range b {
		if !slices.Contains(a, x) {
			once = append(once, x)
		}
	}
	return confirmed, once
}
