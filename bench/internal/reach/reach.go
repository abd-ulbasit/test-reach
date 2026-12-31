// Package reach talks to the tool under test, only through its commands.
//
// It exists to keep the judge apart: nothing here imports the rule. If a plan were read wrongly
// (a test taken as selected that the tool said to skip), real misses would be hidden.
package reach

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"slices"
)

// Plan mirrors the JSON of "reach plan -json".
type Plan struct {
	Old, New   string
	Everything []string
	Tests      []Decision
	Accounted  []Difference
}

// Decision is the answer for one test.
type Decision struct {
	Test    string
	Run     bool
	Reasons []Reason
	Millis  int64
}

// Reason says why a test runs.
type Reason struct{ Row, What string }

// Difference is one thing that differs between the versions.
type Difference struct {
	Row, What string
	Tests     int
	Why       string
}

// Rows are the lines of the rule that "-without" can switch off.
var Rows = []string{"function", "data", "start-up", "line", "build-info", "file", "folder", "link",
	"environment", "build", "unread-file", "unknown", "new-test", "last-result", "outside-server", "warning",
	"shared-server"}

// Tool is one reach program.
type Tool struct {
	Path   string
	Env    []string // added to the environment of every call
	Config string   // settings file of the rule, "" for none
}

func (t Tool) command(args ...string) *exec.Cmd {
	cmd := exec.Command(t.Path, args...)
	cmd.Env = append(os.Environ(), t.Env...)
	return cmd
}

// output runs a command and returns its standard output; the error carries standard error.
func (t Tool) output(args ...string) ([]byte, error) {
	cmd := t.command(args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("reach %v: %w: %s", args, err, tail(stderr.String()))
	}
	return stdout.Bytes(), nil
}

func tail(s string) string {
	if len(s) > 2000 {
		return s[len(s)-2000:]
	}
	return s
}

// Arm writes a copy of a program that the recorder can watch.
func (t Tool) Arm(program, out string) error {
	_, err := t.output("arm", program, "-o", out)
	return err
}

// Record runs command under the recorder and writes one record per mark into dir. source is the
// tree that the tests see. env is the whole environment of the recorder, and so of what it starts.
func (t Tool) Record(dir, source string, ignore []string, command, env []string) error {
	args := []string{"record", "-o", dir, "-C", source}
	for _, prefix := range ignore {
		args = append(args, "-ignore", prefix)
	}
	cmd := exec.Command(t.Path, append(append(args, "--"), command...)...)
	cmd.Env = append(slices.Clone(env), t.Env...)
	var output bytes.Buffer
	cmd.Stdout, cmd.Stderr = &output, &output
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("reach %v: %w: %s", args, err, tail(output.String()))
	}
	return nil
}

// SnapSpec says which version to describe.
type SnapSpec struct {
	Out, Dir    string
	Pkgs, Tests []string
	Ldflags     string
	Tags        string
	EnvFile     string // the whole environment of servers and tests, one NAME=value per line
}

// NoAnswer is "reach plan" ending with an error: it has no answer, so every test must run.
type NoAnswer struct{ Err error }

func (e NoAnswer) Error() string { return e.Err.Error() }

// Snap describes one version.
func (t Tool) Snap(s SnapSpec) error {
	args := []string{"snap", "-o", s.Out, "-C", s.Dir}
	for _, p := range s.Pkgs {
		args = append(args, "-pkg", p)
	}
	for _, p := range s.Tests {
		args = append(args, "-test", p)
	}
	if s.Ldflags != "" {
		args = append(args, "-ldflags", s.Ldflags)
	}
	if s.Tags != "" {
		args = append(args, "-tags", s.Tags)
	}
	if s.EnvFile != "" {
		args = append(args, "-envfile", s.EnvFile)
	}
	if t.Config != "" {
		args = append(args, "-settings", t.Config)
	}
	_, err := t.output(args...)
	return err
}

// Plan asks which tests the difference between two snapshots can reach. tests is a file with
// the names of the tests that exist now. without names a line of the rule to switch off, "" for
// the whole rule.
func (t Tool) Plan(oldSnap, newSnap, tests string, recordings []string, without string) (*Plan, []byte, error) {
	args := []string{"plan", "-old", oldSnap, "-new", newSnap, "-tests", tests}
	for _, r := range recordings {
		args = append(args, "-rec", r)
	}
	if t.Config != "" {
		args = append(args, "-config", t.Config)
	}
	if without != "" {
		args = append(args, "-without", without)
	}
	raw, err := t.output(append(args, "-json")...)
	if err != nil {
		return nil, nil, NoAnswer{err}
	}
	var p Plan
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(&p); err != nil {
		return nil, raw, fmt.Errorf("read plan: %w", err)
	}
	return &p, raw, nil
}

// Selected is the set of tests the plan runs.
func (p *Plan) Selected() map[string]bool {
	s := map[string]bool{}
	for _, d := range p.Tests {
		if d.Run {
			s[d.Test] = true
		}
	}
	return s
}
