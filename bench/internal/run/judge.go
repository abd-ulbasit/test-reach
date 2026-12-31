package run

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"testreach/bench/internal/change"
	"testreach/bench/internal/drive"
	"testreach/bench/internal/reach"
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
		resetErr := backToBase(s.tree)
		repaired, syncErr := change.Sync(s.cfg.Project.Source, s.tree)
		r.Repaired = repaired
		for _, e := range []error{undoErr, resetErr, syncErr} {
			if err == nil && e != nil {
				err = fmt.Errorf("undo the change: %w", e)
			}
		}
	}()
	if err := commit(s.tree, c.ID); err != nil {
		return err
	}
	bin := s.path("bin", "new")
	if buildErr := s.cfg.Project.Build(s.tree, bin, c); buildErr != nil {
		r.Status, r.Error = "nocompile", buildErr.Error()
		return nil
	}
	return s.compare(raw, bin, c, r)
}

// asker asks one tool for its plan, with one line of the rule switched off or "" for none. It
// gives the chosen tests, the plan as it came, and why everything runs.
type asker func(tool reach.Tool, row string) (map[string]bool, []byte, []string, error)

// compare asks for the plan, then finds out what really breaks.
func (s *slot) compare(raw, bin string, c change.Change, r *Result) error {
	tool := s.cfg.toolFor(c)
	old := s.oldSnap(c.Strict)
	if s.cfg.Fake {
		tool.Env = append(slices.Clone(tool.Env), "REACH_FAKE_CHANGE="+filepath.Join(raw, "change.json"))
	}
	tests, broken := s.tests(bin)
	if broken != nil {
		r.NoList = broken.Error()
	}
	if len(tests) == 0 {
		return errors.New("there are no tests, so nothing can break and nothing is judged")
	}
	list := filepath.Join(raw, "tests.txt")
	if err := writeNames(list, tests); err != nil {
		return err
	}
	snapshot := filepath.Join(raw, "new.snap")
	defer os.Remove(snapshot) // snapshots are large; the plans are kept
	if err := s.snap(snapshot, c); err != nil {
		return err
	}
	ask := func(tool reach.Tool, row string) (map[string]bool, []byte, []string, error) {
		// The tool reads recorded files outside the tree as they are now. Each time it is asked they
		// must be as they were while recording, not as this change or an earlier one left them.
		if s.baseSign != nil {
			if err := os.WriteFile(s.signFile(), s.baseSign, 0o644); err != nil {
				return nil, nil, nil, err
			}
		}
		p, out, err := tool.Plan(old, snapshot, list, s.recordings(), row)
		if errors.As(err, &reach.NoAnswer{}) {
			// Without an answer every test runs. It is counted and shown in the report.
			return all(tests), nil, nil, err
		}
		if err != nil {
			return nil, nil, nil, err
		}
		selected := p.Selected()
		if len(p.Everything) > 0 && len(selected) != len(p.Tests) {
			return nil, nil, nil, fmt.Errorf("the plan says everything runs (%v) but skips tests", p.Everything)
		}
		return selected, out, p.Everything, nil
	}
	selected, planJSON, everything, err := ask(tool, "")
	if errors.As(err, &reach.NoAnswer{}) {
		r.NoAnswer, planJSON = err.Error(), []byte(err.Error())
	} else if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(raw, "plan.json"), planJSON, 0o644); err != nil {
		return err
	}
	if err := s.truth(raw, bin, tests, c, r); err != nil {
		return err
	}
	r.Everything = everything
	for _, t := range tests {
		if selected[t.Name] {
			r.Selected = append(r.Selected, t.Name)
		}
	}
	slices.Sort(r.Selected)
	r.Missed = missing(r.Failed, selected)
	r.MissedUnconfirmed = missing(r.Unconfirmed, selected)
	if err := s.reduced(raw, bin, c, selected, r); err != nil {
		return err
	}
	err = s.teeth(raw, r, func(row string) (map[string]bool, []byte, error) {
		selected, out, _, err := ask(tool, row)
		if errors.As(err, &reach.NoAnswer{}) {
			err = nil
		}
		return selected, out, err
	})
	if err != nil {
		return err
	}
	return s.shared(raw, bin, tests, c, r, ask)
}

func all(tests []drive.Test) map[string]bool {
	out := map[string]bool{}
	for _, t := range tests {
		out[t.Name] = true
	}
	return out
}

func writeNames(path string, tests []drive.Test) error {
	var b strings.Builder
	for _, t := range tests {
		b.WriteString(t.Name + "\n")
	}
	return os.WriteFile(path, []byte(b.String()), 0o644)
}

// reduced runs only the selected tests, in the same order, as a user of the plan would. A selected
// test that fails in the full run can pass there, because a skipped test no longer leaves behind
// what made it fail, in a file or in a service: then the skip hid the failure.
func (s *slot) reduced(raw, bin string, c change.Change, selected map[string]bool, r *Result) error {
	var suspects []string
	for _, f := range r.Failed {
		if selected[f] {
			suspects = append(suspects, f)
		}
	}
	if !s.hasServers(bin) || len(suspects) == 0 || len(r.Selected) >= r.Tests {
		return nil
	}
	all, _ := s.tests(bin) // the error is in the result already
	tests := slices.DeleteFunc(all, func(t drive.Test) bool { return !selected[t.Name] })
	r.Reduced = true
	for _, name := range []string{"reduced1", "reduced2"} {
		results, err := s.run(raw, name, bin, tests, c, true)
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
func (s *slot) teeth(raw string, r *Result, plan func(row string) (map[string]bool, []byte, error)) error {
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
// after a panic at start-up, gets the tests of the base, which then fail. broken says why.
func (s *slot) tests(bin string) (tests []drive.Test, broken error) {
	tests, broken = s.cfg.Project.List(s.tree, bin)
	if broken == nil {
		return tests, nil
	}
	tests = nil
	for _, t := range s.baseTests {
		t.Bin = filepath.Join(bin, filepath.Base(t.Bin))
		tests = append(tests, t)
	}
	return tests, broken
}

// truth runs every test, each with servers of its own as while recording.
func (s *slot) truth(raw, bin string, tests []drive.Test, c change.Change, r *Result) (err error) {
	r.Tests = len(tests)
	r.Failed, r.Unconfirmed, r.Outputs, err = s.twice(raw, "run", bin, tests, c, true)
	return err
}

// twice runs every test, and once more if any failed. A failure counts when it happens twice.
func (s *slot) twice(raw, name, bin string, tests []drive.Test, c change.Change, fresh bool) (failed, once []string, output map[string]string, err error) {
	first, err := s.run(raw, name+"1", bin, tests, c, fresh)
	if err != nil || len(failures(first)) == 0 {
		return nil, nil, nil, err
	}
	second, err := s.run(raw, name+"2", bin, tests, c, fresh)
	if err != nil {
		return nil, nil, nil, err
	}
	failed, once = both(failures(first), failures(second))
	return failed, once, outputs(second), nil
}

func (s *slot) run(raw, name, bin string, tests []drive.Test, c change.Change, fresh bool) ([]drive.Result, error) {
	results, err := s.execute(s.path(name), bin, tests, c, fresh)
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
