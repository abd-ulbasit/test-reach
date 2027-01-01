package plant

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"testreach/bench/internal/change"
)

// Judge holds what is the same for every change of a job.
type Judge struct {
	M        Machine
	Tests    []string                 // all tests
	Limit    map[string]time.Duration // the longest one test may take
	Over     func() bool              // the job's time is up, nil for never
	Sabotage Sabotage
}

var (
	errOver = errors.New("the time of the job was up")
	errBase = errors.New("the servers did not come up without the change")
)

// one is the judging of one change.
type one struct {
	*Judge
	r       *Result
	planted bool // the change is applied and built
}

// Judge plants one change and finds out what it really breaks.
func (j *Judge) Judge(c change.Change) Result {
	r := &Result{Change: c, Sabotage: j.Sabotage.String(), Status: Judged, Tests: len(j.Tests), Seconds: map[string]float64{}}
	r.Library, r.Startup, r.TestCode = classify(c)
	o := &one{Judge: j, r: r}
	err := o.judge()
	if undo := j.M.Undo(); undo != nil && err == nil {
		err = fmt.Errorf("undo the change: %w", undo)
	}
	switch {
	case errors.Is(err, ErrNoCompile):
		r.Status, r.Error = NoCompile, err.Error()
	case errors.Is(err, errOver), errors.Is(err, errBase):
		r.Status, r.Error = NotJudged, err.Error()
	case err != nil:
		r.Status, r.Error = Failed, err.Error()
	}
	return *r
}

func (o *one) timed(step string, f func() error) error {
	start := time.Now()
	err := f()
	o.r.Seconds[step] += time.Since(start).Seconds()
	return err
}

func (o *one) plant() error {
	if o.planted {
		return nil
	}
	if err := o.timed("apply", func() error { return o.M.Apply(o.r.Change) }); err != nil {
		return err
	}
	if err := o.timed("build", o.M.Build); err != nil {
		return err
	}
	o.planted = true
	return nil
}

func (o *one) unplant() error {
	o.planted = false
	if err := o.M.Undo(); err != nil {
		return fmt.Errorf("undo the change: %w", err)
	}
	return nil
}

// plan asks the rule. It says whether there is anything to run: a plan that chooses every test
// can not be a wrong skip, and nothing is run for it.
func (o *one) plan() (run bool, err error) {
	err = o.timed("plan", func() (err error) {
		o.r.Plans, err = o.M.Plan(o.Tests)
		return err
	})
	if err != nil {
		return false, err
	}
	p := &o.r.Plans
	if t := o.Sabotage.Test; o.r.Change.ID == o.Sabotage.Change && p.Both.Selected[t] {
		for _, a := range []Answer{p.A, p.B, p.Both} {
			delete(a.Selected, t)
		}
		o.r.Removed = t
	}
	o.r.Chosen, o.r.ChosenA, o.r.ChosenB = count(o.Tests, p.Both), count(o.Tests, p.A), count(o.Tests, p.B)
	switch {
	case p.Both.NoAnswer != "":
		o.r.Status, o.r.Error = NoAnswer, p.Both.NoAnswer
		return false, nil
	case o.r.Chosen == len(o.Tests):
		o.r.Status = All
		return false, nil
	}
	return true, nil
}

func count(tests []string, a Answer) (n int) {
	for _, t := range tests {
		if a.Selected[t] {
			n++
		}
	}
	return n
}

// judge runs every skipped test, and then selected ones until the change is known to break a
// test.
func (o *one) judge() error {
	if err := o.plant(); err != nil {
		return err
	}
	if run, err := o.plan(); !run || err != nil {
		return err
	}
	skipped, selected := o.split()
	o.r.Skipped = skipped
	failed, err := o.withChange(skipped)
	if err != nil {
		o.r.NotRun = failed.left
		return err
	}
	if err := o.withoutChange(failed.twice); err != nil {
		return err
	}
	// Selected ones, in the order in which they are likely to break, until one is proven.
	for len(o.r.Broken) == 0 && len(selected) > 0 {
		if err := o.plant(); err != nil {
			return err
		}
		next := -1
		for i, t := range selected {
			twice, err := o.failsTwice(t)
			if err != nil {
				return err
			}
			if twice {
				next = i
				break
			}
		}
		if next < 0 {
			return nil
		}
		if err := o.withoutChange(selected[next : next+1]); err != nil {
			return err
		}
		selected = selected[next+1:]
	}
	return nil
}

// split divides the tests into skipped and selected. Selected ones with a changed function or
// data as the reason come first.
func (o *one) split() (skipped, selected []string) {
	for _, t := range o.Tests {
		if o.r.Plans.Both.Selected[t] {
			selected = append(selected, t)
		} else {
			skipped = append(skipped, t)
		}
	}
	later := func(t string) int {
		for _, why := range o.r.Plans.Both.Reasons[t] {
			if strings.HasPrefix(why, "function ") || strings.HasPrefix(why, "data ") {
				return 0
			}
		}
		return 1
	}
	slices.SortStableFunc(selected, func(a, b string) int { return later(a) - later(b) })
	return skipped, selected
}

type failures struct {
	twice []string // failed twice with the change
	left  []string // did not run
}

// withChange runs every one of the skipped tests. There is no time limit but the job's.
func (o *one) withChange(tests []string) (f failures, err error) {
	for i, t := range tests {
		twice, err := o.failsTwice(t)
		if err != nil {
			f.left = tests[i:]
			return f, err
		}
		if twice {
			f.twice = append(f.twice, t)
		}
	}
	return f, nil
}

// failsTwice runs a test with the change, and again if it failed. Once the servers have not
// come up for two runs in a row, the change is taken to stop them: every test then fails.
func (o *one) failsTwice(t string) (bool, error) {
	if o.r.ServersDown {
		for _, run := range []string{"first", "second"} {
			o.r.Runs = append(o.r.Runs, Attempt{Test: t, Run: run, NoServers: true})
		}
		return true, nil
	}
	ran := func(label string) (failed, up bool, err error) {
		if o.Over != nil && o.Over() {
			return false, false, errOver
		}
		passed, up := o.run(t, label)
		return !passed, up, nil
	}
	first, up, err := ran("first")
	if err != nil || !first {
		return false, err
	}
	second, again, err := ran("second")
	if err != nil {
		return false, err
	}
	if !second {
		o.r.Once = append(o.r.Once, t)
		return false, nil
	}
	o.r.ServersDown = !up && !again
	return true, nil
}

// withoutChange runs each test that failed twice on the unchanged programs, twice. Only one
// that passes both times was broken by the change.
func (o *one) withoutChange(tests []string) error {
	if len(tests) == 0 {
		return nil
	}
	if err := o.unplant(); err != nil {
		return err
	}
	return o.timed("without", func() error {
		for _, t := range tests {
			passes := true
			for range 2 {
				if o.Over != nil && o.Over() {
					return errOver
				}
				passed, up := o.run(t, "without")
				if !up {
					return errBase
				}
				passes = passed && passes
			}
			if passes {
				o.broke(t)
			} else {
				o.r.WithoutToo = append(o.r.WithoutToo, t)
			}
		}
		return nil
	})
}

func (o *one) broke(t string) {
	p := o.r.Plans
	o.r.Broken = append(o.r.Broken, Broken{Test: t, Skipped: !p.Both.Selected[t],
		SkippedByA: !p.A.Selected[t], SkippedByB: !p.B.Selected[t]})
	if why := p.Both.Reasons[t]; len(why) > 0 {
		if o.r.Reasons == nil {
			o.r.Reasons = map[string][]string{}
		}
		o.r.Reasons[t] = why[:min(len(why), 5)]
	}
}

// run gives a test fresh servers, runs it and logs how it ended.
func (o *one) run(t, label string) (passed, up bool) {
	start := time.Now()
	up = o.restart()
	passed = up && o.M.Run(t, label, o.Limit[t])
	o.r.Runs = append(o.r.Runs, Attempt{Test: t, Run: label, Passed: passed, NoServers: !up,
		Seconds: time.Since(start).Seconds()})
	return passed, up
}

// restart tries twice: a server that fails to start once is not yet the change's doing.
func (o *one) restart() (up bool) {
	start := time.Now()
	defer func() { o.r.Seconds["restarts"] += time.Since(start).Seconds() }()
	if o.M.Restart() == nil {
		return true
	}
	if o.M.Restart() == nil {
		o.r.SlowStart++
		return true
	}
	return false
}
