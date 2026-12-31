// Package plant judges planted bugs by really running the tests: what broke, and which of the
// broken tests the rule would have skipped.
//
// It exists because a rule that is only compared with itself says nothing about a missed test.
// If a verdict here were wrong in the soft direction, a wrong skip would be reported as noise.
// The machine that builds and runs sits behind an interface, so the verdicts are tested
// without a cluster.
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
	Reasons    map[string][]string `json:"-"`
	Everything []string
	NoAnswer   string // the plan failed, so every test runs
}

// Plans are the answers for one changed version. A decides. B is the other order's recordings,
// Both is both orders as the settings ask for.
type Plans struct{ A, B, Both Answer }

// Machine builds a changed version and runs tests against it.
type Machine interface {
	// Apply plants the change. Undo takes it out and puts the unchanged programs back; it may
	// be called twice.
	Apply(c change.Change) error
	Undo() error
	Build() error
	Plan(tests []string) (Plans, error)
	// Restart stops the shared servers and starts them. An error means they did not come up.
	Restart() error
	// Run runs one test against the running servers. label names the log that is kept when it
	// fails.
	Run(test, label string, limit time.Duration) bool
}

// Wrong is a broken test that the plan skipped.
type Wrong struct {
	Test string
	// Alone is how the test ends by itself on fresh servers with the change: "fails", "passes"
	// (then only an earlier test makes it break, a gap the design names) or "not run".
	Alone string
	// SkippedByB and SkippedByBoth say whether the other plans skip it too.
	SkippedByB, SkippedByBoth bool
}

// Result is one planted change.
type Result struct {
	Change                     change.Change
	Library, Startup, TestCode bool
	Status                     string // "ok", "nocompile" or "error"
	Error                      string `json:",omitempty"`
	Tests                      int
	Plans                      Plans
	Selected                   []string // by plan A, as it was used
	SelectedB, SelectedBoth    int
	Broken                     []string `json:",omitempty"` // failed twice with the change, passes without
	Unstable                   []string `json:",omitempty"` // failed, then passed
	Unconfirmed                []string `json:",omitempty"` // failed once, was selected, not run again
	NotRun                     []string `json:",omitempty"` // the time for this change was over
	WithoutToo                 []string `json:",omitempty"` // fails without the change too: not counted
	ServersDown                bool
	SlowStart                  int `json:",omitempty"` // starts that failed and then worked
	Wrong                      []Wrong
	BrokenReasons              map[string][]string `json:",omitempty"`
	Seconds                    map[string]float64
}
