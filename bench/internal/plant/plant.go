// Package plant judges planted bugs by really running the tests: which changes broke a test,
// and whether the rule would have skipped one of the broken tests.
//
// It exists because a rule that is only compared with itself says nothing about a missed test.
// If a verdict here were wrong in the soft direction, a wrong skip would be reported as noise,
// or a change that proves nothing would lower the upper limit. The machine that builds and
// runs sits behind an interface, so the verdicts are tested without a cluster.
package plant

import (
	"errors"
	"time"

	"testreach/bench/internal/change"
)

// ErrNoCompile is a planted change that does not build. It is noted and not counted.
var ErrNoCompile = errors.New("does not compile")

// Answer is what one plan said.
type Answer struct {
	Selected   map[string]bool     `json:"-"`
	Reasons    map[string][]string `json:"-"` // "row what"
	Everything []string
	NoAnswer   string // the plan failed, so every test runs
}

// Plans are the answers for one changed version. Both, from the recordings of both orders with
// the settings as they are, decides. A and B, from one order each, are reported next to it. They
// are empty if Both runs every test: then nothing is run and they are not asked.
type Plans struct{ A, B, Both Answer }

// Machine builds a changed version and runs tests against it.
type Machine interface {
	// Apply plants the change. Undo takes it out and puts the unchanged programs back; it may
	// be called twice. Build builds what is planted.
	Apply(c change.Change) error
	Undo() error
	Build() error
	Plan(tests []string) (Plans, error)
	// Restart stops the servers, empties what they keep and starts them, which every run of a
	// test gets for itself. An error means they did not come up.
	Restart() error
	// Run runs one test against the servers that run. label names the log that is kept when it
	// fails.
	Run(test, label string, limit time.Duration) bool
}

// What became of a change.
const (
	Judged    = "judged"    // tests were run and the question is answered
	All       = "all"       // the plan chose every test: nothing was run, nothing is known
	NoAnswer  = "noanswer"  // the plan failed, so every test would run
	NoCompile = "nocompile" // the change does not build
	NotJudged = "notjudged" // a test that had to run did not: never counted as "not missed"
	Failed    = "error"     // the study itself went wrong
)

// Broken is a test that failed twice with the change and passed twice without it.
type Broken struct {
	Test string
	// SkippedByA and SkippedByB say what the plans from one order would have done.
	Skipped, SkippedByA, SkippedByB bool
}

// Attempt is one run of one test.
type Attempt struct {
	Test string
	Run  string // "first" or "second" with the change, "without" it
	// Passed is false also when the test could not start because NoServers.
	Passed    bool
	NoServers bool `json:",omitempty"` // the servers did not come up, or had stopped doing so
	Seconds   float64
}

// SkippedRan counts the skipped tests with a logged run with the change.
func (r Result) SkippedRan() (n int) {
	with := map[string]bool{}
	for _, a := range r.Runs {
		with[a.Test] = with[a.Test] || a.Run == "first"
	}
	for _, t := range r.Skipped {
		if with[t] {
			n++
		}
	}
	return n
}

// Result is one planted change.
type Result struct {
	Sabotage                   string `json:",omitempty"` // the switch of the run, see Sabotage
	Removed                    string `json:",omitempty"` // the test it took out of this change's chosen ones
	Change                     change.Change
	Library, Startup, TestCode bool
	Status                     string
	Error                      string `json:",omitempty"`
	Tests                      int    // all tests
	Chosen, ChosenA, ChosenB   int
	Plans                      Plans
	Skipped                    []string  `json:",omitempty"` // tests the deciding plan skips
	Runs                       []Attempt `json:",omitempty"` // every run of a test, in order
	Broken                     []Broken  `json:",omitempty"`
	Once                       []string  `json:",omitempty"` // failed once with the change, then passed
	WithoutToo                 []string  `json:",omitempty"` // fails without the change too
	NotRun                     []string  `json:",omitempty"` // skipped tests that did not run
	ServersDown                bool
	SlowStart                  int                 `json:",omitempty"` // starts that failed and then worked
	Reasons                    map[string][]string `json:",omitempty"` // of the broken tests
	Seconds                    map[string]float64
}

// Missed are the broken tests that the deciding plan skipped: the wrong skips.
func (r Result) Missed() (out []Broken) {
	for _, b := range r.Broken {
		if b.Skipped {
			out = append(out, b)
		}
	}
	return out
}

// Counted says whether the change is one of those the upper limit is taken over: it broke a
// test and the plan skipped at least one. A wrong skip that is proven counts even if the
// change could not be finished.
func (r Result) Counted() bool {
	if len(r.Missed()) > 0 {
		return true
	}
	return r.Status == Judged && len(r.Broken) > 0 && r.Chosen < r.Tests
}
