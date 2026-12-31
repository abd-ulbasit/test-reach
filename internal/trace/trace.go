// Package trace runs a command with everything it starts under ptrace, and records what
// each process ran and read between two marks.
//
// It exists to see a test from outside, without rebuilding anything. If it lost an event
// without saying so, a test that depends on it would be skipped wrongly: every error in the
// middle of a recording therefore becomes a warning in the record.
package trace

import "time"

// Options say what to record.
type Options struct {
	Dir     string   // where the records go
	Ignore  []string // path prefixes that are not inputs
	Indexes []string // index files, or folders of them, besides PROGRAM.reach
	Name    string   // name of the only record, if the command never marks
	Argv    []string
	Source  string // a folder of the source tree that the tests see; "" if there is none
}

// SockEnv is how a program under the recorder finds it.
const SockEnv = "REACH_SOCK"

// Request is what "reach mark" sends.
type Request struct {
	Name   string
	Status string
	Setup  bool
	Wait   time.Duration // wait for the programs to go quiet, at most this long
}

// Reply is what the recorder answers once the record is written.
type Reply struct{ Error string }
