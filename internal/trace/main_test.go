//go:build linux

package trace_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
)

var testPrograms = []string{"straight", "race", "child", "forker", "server", "preempt", "timer", "env", "lines", "files",
	"conn", "asm", "sig", "reexec", "held", "types", "srv", "restarts", "watch",
	"silent", "door", "typelist", "entries", "orphan"}

func TestMain(m *testing.M) {
	// A test program that crashes must not leave a memory dump in the source tree.
	syscall.Setrlimit(syscall.RLIMIT_CORE, &syscall.Rlimit{})
	dir, err := os.MkdirTemp("", "reach-test")
	if err == nil {
		err = prepare(dir)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "the recorder's tests can not run:", err)
		os.RemoveAll(dir)
		os.Exit(1)
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

// prepare builds reach and the test programs, unless they were handed in, and checks that
// this machine lets a program trace its children.
func prepare(dir string) error {
	if os.Getenv("REACH_BIN") == "" {
		if err := build(dir); err != nil {
			return err
		}
	}
	probe := exec.Command(os.Getenv("REACH_BIN"), "record", "-o", filepath.Join(dir, "probe"), "--", "/bin/true")
	if out, err := probe.CombinedOutput(); err != nil {
		return fmt.Errorf("recording /bin/true failed: %v\n%s\nThe tests need ptrace and seccomp: a kernel with "+
			"kernel.yama.ptrace_scope below 2, or CAP_SYS_PTRACE (docker: --cap-add SYS_PTRACE)", err, out)
	}
	return nil
}

func build(dir string) error {
	bin, td := filepath.Join(dir, "reach"), filepath.Join(dir, "td")
	goBuild := func(in string, args ...string) error {
		c := exec.Command("go", append([]string{"build"}, args...)...)
		c.Dir, c.Env = in, append(os.Environ(), "CGO_ENABLED=0")
		if out, err := c.CombinedOutput(); err != nil {
			return fmt.Errorf("go build %v in %s: %v\n%s", args, in, err, out)
		}
		return nil
	}
	if err := goBuild(".", "-o", bin, "testreach/cmd/reach"); err != nil {
		return err
	}
	for _, p := range testPrograms {
		if err := goBuild("testdata", "-o", filepath.Join(td, p), "./"+p); err != nil {
			return err
		}
	}
	for _, args := range [][]string{
		{"-o", filepath.Join(td, "covdata"), "cmd/covdata"},
		{"-ldflags=-s", "-o", filepath.Join(td, "stripped"), "./straight"},
		{"-cover", "-coverpkg=all", "-gcflags=all=-l", "-o", filepath.Join(td, "big"), "./big"},
	} {
		if err := goBuild("testdata", args...); err != nil {
			return err
		}
	}
	os.Setenv("REACH_BIN", bin)
	os.Setenv("REACH_TD", td)
	return nil
}
