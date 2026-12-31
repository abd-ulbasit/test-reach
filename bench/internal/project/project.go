// Package project says how each project under test is built, run and described.
//
// It exists so that the runner knows nothing about a particular project. If a build here
// differed from the one the snapshot describes, the tool would be judged on another program.
package project

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"testreach/bench/internal/change"
	"testreach/bench/internal/drive"
)

// Project is one code base under test.
type Project struct {
	Name     string
	Source   string            // the pristine tree
	Env      map[string]string // the stable variables: given to every process and to "snap -env"
	OtherEnv map[string]string // another value for some of them, for planted changes
	TestEnv  []string          // variables the tests read by name
	X        string            // the -X version value of the base, "" for none
	LinkDirs []string          // folders that tests reach through links they make themselves
	Patterns []string          // "go list" patterns that cover everything the tests build

	Binaries []string // what Build writes into the program folder
	Recorded []string // the ones the recorder watches
	Pkgs     []string // for "snap -pkg"
	Tests    []string // for "snap -test"

	build   func(p *Project, tree, bin string, c change.Change) error
	list    func(tree, bin string) ([]drive.Test, error)
	servers func(tree, bin, addr string) []drive.Server
	// Extra are further variables of the fixed environment, nil for none.
	Extra   func(bin, work, addr, outsideAddr, signFile string, goEnv map[string]string) []string
	Outside string // a program started outside the recorder, "" for none
}

// Ldflags are the linker flags of a version.
func (p *Project) Ldflags(c change.Change) string {
	var flags []string
	x := p.X
	if c.X != "" {
		x = c.X
	}
	if x != "" {
		flags = append(flags, "-X main.version="+x)
	}
	if c.Ldflags != "" {
		flags = append(flags, c.Ldflags)
	}
	return strings.Join(flags, " ")
}

// Vars are the stable variables of a version, as NAME=VALUE, sorted.
func (p *Project) Vars(c change.Change) []string {
	all := map[string]string{}
	for k, v := range p.Env {
		all[k] = v
	}
	for k, v := range c.Env {
		all[k] = v
	}
	var out []string
	for k, v := range all {
		out = append(out, k+"="+v)
	}
	sort.Strings(out)
	return out
}

// Build compiles the tree into the program folder. An error means the change does not compile.
func (p *Project) Build(tree, bin string, c change.Change) error {
	if err := os.RemoveAll(bin); err != nil {
		return err
	}
	if err := os.MkdirAll(bin, 0o755); err != nil {
		return err
	}
	return p.build(p, tree, bin, c)
}

// List is every test of the built version.
func (p *Project) List(tree, bin string) ([]drive.Test, error) { return p.list(tree, bin) }

// Servers are the processes that run over all tests.
func (p *Project) Servers(tree, bin, addr string) []drive.Server {
	if p.servers == nil {
		return nil
	}
	return p.servers(tree, bin, addr)
}

func goCommand(dir string, args ...string) error {
	cmd := exec.Command("go", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOWORK=off", "GOFLAGS=-buildvcs=false")
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("go %s: %w: %s", strings.Join(args, " "), err, lastBytes(out, 1500))
	}
	return nil
}

func lastBytes(b []byte, n int) []byte {
	if len(b) > n {
		return b[len(b)-n:]
	}
	return b
}

// testNames asks a test binary for its tests.
func testNames(bin, dir string) ([]string, error) {
	cmd := exec.Command(bin, "-test.list", "^Test")
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("list tests of %s: %w", filepath.Base(bin), err)
	}
	var names []string
	for _, line := range strings.Split(string(out), "\n") {
		if strings.HasPrefix(line, "Test") {
			names = append(names, line)
		}
	}
	return names, nil
}
