package plant

import (
	"errors"
	"fmt"
	"slices"
	"time"

	"testreach/bench/internal/change"
)

// Judge holds what is the same for every change of a job.
type Judge struct {
	M     Machine
	Tests []string                 // the tests that pass on the unchanged version, in run order
	Limit map[string]time.Duration // the longest one test may take
	Pass  time.Duration            // the longest one run over all tests may take
	// ConfirmSelected and Alone bound the extra runs of one change. Skipped tests that failed are
	// always run again.
	ConfirmSelected, Alone int
	// Sabotage makes every plan skip everything. It is the planted mistake that the judge must
	// report as a wrong skip.
	Sabotage bool
}

// Judge plants one change and finds out what it really breaks.
func (j *Judge) Judge(c change.Change) (r Result) {
	r = Result{Change: c, Status: "ok", Tests: len(j.Tests), Seconds: map[string]float64{}}
	r.Library, r.Startup, r.TestCode = classify(c)
	err := j.judge(c, &r)
	if undo := j.M.Undo(); undo != nil && err == nil {
		err = fmt.Errorf("undo the change: %w", undo)
	}
	switch {
	case errors.Is(err, ErrNoCompile):
		r.Status, r.Error = "nocompile", err.Error()
	case err != nil:
		r.Status, r.Error = "error", err.Error()
	}
	return r
}

func (j *Judge) judge(c change.Change, r *Result) error {
	if err := timed(r, "apply", func() error { return j.M.Apply(c) }); err != nil {
		return err
	}
	if err := timed(r, "build", j.M.Build); err != nil {
		return err
	}
	err := timed(r, "plan", func() (err error) {
		r.Plans, err = j.M.Plan(j.Tests)
		return err
	})
	if err != nil {
		return err
	}
	if j.Sabotage {
		r.Plans.A.Selected, r.Plans.B.Selected, r.Plans.Both.Selected = nil, nil, nil
	}
	r.Selected = slices.DeleteFunc(slices.Clone(j.Tests), func(t string) bool { return !r.Plans.A.Selected[t] })
	r.SelectedB, r.SelectedBoth = count(j.Tests, r.Plans.B), count(j.Tests, r.Plans.Both)

	start := time.Now()
	if err := j.withChange(r); err != nil {
		return err
	}
	r.Seconds["tests"] = time.Since(start).Seconds()
	j.alone(r)
	if err := j.M.Undo(); err != nil {
		return fmt.Errorf("undo the change: %w", err)
	}
	start = time.Now()
	err = j.withoutChange(r)
	r.Seconds["base"] = time.Since(start).Seconds()
	for _, t := range r.Broken {
		if why := r.Plans.A.Reasons[t]; len(why) > 0 {
			why = why[:min(len(why), 5)] // enough to see why, not the whole plan
			if r.BrokenReasons == nil {
				r.BrokenReasons = map[string][]string{}
			}
			r.BrokenReasons[t] = why
		}
	}
	return err
}

func timed(r *Result, step string, f func() error) error {
	start := time.Now()
	err := f()
	r.Seconds[step] = time.Since(start).Seconds()
	return err
}

func count(tests []string, a Answer) (n int) {
	for _, t := range tests {
		if a.Selected[t] {
			n++
		}
	}
	return n
}

// withChange finds the broken tests: those that fail twice in a row.
func (j *Judge) withChange(r *Result) error {
	failed, up := j.pass(r, "first", j.Tests)
	if !up {
		r.ServersDown, r.Broken = true, slices.Clone(j.Tests) // two starts failed
	} else if len(failed) > 0 {
		if err := j.confirm(r, failed); err != nil {
			return err
		}
	}
	for _, t := range r.Broken {
		if !r.Plans.A.Selected[t] {
			r.Wrong = append(r.Wrong, Wrong{Test: t, Alone: "not run",
				SkippedByB: !r.Plans.B.Selected[t], SkippedByBoth: !r.Plans.Both.Selected[t]})
		}
	}
	return nil
}

// confirm runs the failed tests again. One that then passes may need the tests before it, as in
// the first run, so those get a third try: the whole run up to the last of them.
func (j *Judge) confirm(r *Result, failed []string) error {
	var again []string
	selected := 0
	for _, t := range failed {
		if r.Plans.A.Selected[t] {
			if selected == j.ConfirmSelected {
				r.Unconfirmed = append(r.Unconfirmed, t)
				continue
			}
			selected++
		}
		again = append(again, t)
	}
	second, up := j.pass(r, "second", again)
	if !up {
		return errors.New("the servers did not come up to confirm the failures")
	}
	var passed []string
	for _, t := range again {
		if slices.Contains(second, t) {
			r.Broken = append(r.Broken, t)
		} else if !slices.Contains(r.NotRun, t) {
			passed = append(passed, t)
		}
	}
	return j.inOrder(r, passed)
}

func (j *Judge) inOrder(r *Result, passed []string) error {
	if len(passed) == 0 {
		return nil
	}
	last := slices.Index(j.Tests, passed[len(passed)-1])
	third, up := j.pass(r, "third", j.Tests[:last+1])
	if !up {
		return errors.New("the servers did not come up to confirm the failures")
	}
	for _, t := range passed {
		if slices.Contains(third, t) {
			r.Broken = append(r.Broken, t)
		} else {
			r.Unstable = append(r.Unstable, t)
		}
	}
	slices.SortStableFunc(r.Broken, func(a, b string) int { return slices.Index(j.Tests, a) - slices.Index(j.Tests, b) })
	return nil
}

// restart tries twice: a server that fails to start once is not yet the change's doing.
func (j *Judge) restart(r *Result) bool {
	if j.M.Restart() == nil {
		return true
	}
	if j.M.Restart() == nil {
		r.SlowStart++
		return true
	}
	return false
}

// pass runs the tests in order on freshly started servers and returns those that failed.
func (j *Judge) pass(r *Result, label string, tests []string) (failed []string, up bool) {
	if !j.restart(r) {
		return nil, false
	}
	start := time.Now()
	for i, t := range tests {
		if time.Since(start) > j.Pass {
			for _, rest := range tests[i:] {
				if !slices.Contains(r.NotRun, rest) {
					r.NotRun = append(r.NotRun, rest)
				}
			}
			break
		}
		if !j.M.Run(t, label, j.Limit[t]) {
			failed = append(failed, t)
		}
	}
	return failed, true
}

// alone runs each skipped broken test by itself on fresh servers, with the change.
func (j *Judge) alone(r *Result) {
	for i := range r.Wrong {
		if i == j.Alone {
			return
		}
		r.Wrong[i].Alone = "fails"
		if j.restart(r) && j.M.Run(r.Wrong[i].Test, "alone", j.Limit[r.Wrong[i].Test]) {
			r.Wrong[i].Alone = "passes"
		}
	}
}

// withoutChange runs the broken tests on the unchanged programs. A test that fails now was not
// broken by the change, or a change before this one has left the cluster dirty.
func (j *Judge) withoutChange(r *Result) error {
	var check []string
	selected := 0
	for _, t := range r.Broken {
		if r.Plans.A.Selected[t] {
			if selected == j.ConfirmSelected {
				continue
			}
			selected++
		}
		check = append(check, t)
	}
	if len(check) == 0 {
		return nil
	}
	failed, up := j.pass(r, "base", check)
	if !up {
		return errors.New("the servers did not come up without the change")
	}
	for i, w := range r.Wrong {
		// With shared servers it passed. It also has to pass alone, as it was run with the change.
		if i < j.Alone && !slices.Contains(failed, w.Test) && (!j.restart(r) || !j.M.Run(w.Test, "base-alone", j.Limit[w.Test])) {
			failed = append(failed, w.Test)
		}
	}
	r.WithoutToo = failed
	r.Broken = slices.DeleteFunc(r.Broken, func(t string) bool { return slices.Contains(failed, t) })
	r.Wrong = slices.DeleteFunc(r.Wrong, func(w Wrong) bool { return slices.Contains(failed, w.Test) })
	return nil
}
