//go:build linux

package trace_test

import (
	"context"
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

// planted is one mistake: in FILE the text old becomes new. For a system call old is "" and new
// is the name of the call that leaves the table.
type planted struct{ what, file, old, new string }

var mistakes = []planted{
	{"nothing planted", "trap.go", "package trace", "package trace"},
	{"traps are not put back at a mark", "mark.go", "\t\tt.rearm(a.sp)\n", ""},
	{"traps are not put back in a forked child", "events.go", "\tt.rearm(sp)\n\treturn sp", "\treturn sp"},
	{"a trap that can not be put back gives no warning", "trap.go", `sp.proc.Stick("a trap could not be put back, later calls are not seen: %v", err)`, "_ = err"},
	{"a forked child forgets what ran in its parent", "book/book.go", "[]set{parent.hit, parent.live}", "[]set{}"},
	{"a forked child forgets its parent's warnings", "book/book.go", "\tc.Inherit(parent)\n", ""},
	{"a started program forgets the warnings of the process it came from", "exec.go", "sp.proc = t.book.Start(progID, exe, exeSHA, args)\n\tsp.proc.Inherit(old.proc)", "sp.proc = t.book.Start(progID, exe, exeSHA, args)"},
	{"no warning if types are listed and typesByString is gone", "trap.go", "if !sp.prog.typesByName && listsTypes", "if false && listsTypes"},
	{"no warning for a call we do not follow", "syscalls.go", `sp.proc.Stick("used %s, which is not followed", c.name)`, "_ = c"},
	{"no warning for a 32 bit call", "syscalls.go", `sp.proc.Stick("system call %d was made in 32 bit mode and is not followed", nr)`, "_ = nr"},
	{"32 bit calls pass the filter", "seccomp.go", "ret(retTrace | foreignCall), ld(0)}", "ret(retAllow), ld(0)}"},
	{"no warning for CLONE_UNTRACED", "syscalls.go", `sp.proc.Stick("started a process that can not be traced (CLONE_UNTRACED)")`, "_ = c"},
	{"no warning if a name can not be read", "syscalls.go", `sp.proc.Stick("%s: %v", c.name, err)`, "_ = err"},
	{"no warning if a thread does not stop for a mark", "mark.go", `th.sp.proc.Stick("thread %d did not stop for a mark: what it was running is unknown", th.tid)`, "_ = th"},
	{"no warning if a file changes while it is hashed", "hash.go", "err == nil && (e != nil ||", "false && (e != nil ||"},
	{"no warning for a file that is too big to hash", "files.go", `return failed(fmt.Errorf("%s is over %d MB and was not hashed", f.Real, maxHashed>>20))`, "return nil"},
	{"no warning if a hash fails", "book/book.go", "warn[err.Error()] = true", "_ = err"},
	{"no warning if a program dies of a trap", "events.go", `t.lost(th, "the program died of SIGTRAP")`, "_ = th"},
	{"no warning for a program written during the run", "exec.go", "if t.written[exe] {", "if false {"},
	{"functions without a trap are not listed", "arm/arm.go", "ix.NoTrap = append(ix.NoTrap, fn.Names...)", ""},
	{"duffzero and duffcopy are taken for watched", "arm/arm.go", " && !enteredInside(fn.Names)", ""},
	{"no warning for a probe that can not run", "exec.go", "probeFor(fn.Names) != nil && !hostArch.Knows(fn.Orig)", "false"},
	{"O_PATH leaves no entry", "files.go", "\t\tt.file(sp, tid, record.Stat, name, !noFollow)\n\t\treturn", "\t\treturn"},
	{"creating leaves no trace of having looked", "files.go", "entry(record.Stat, nil) // it looked", "// it looked"},
	{"writing into an old file leaves no trace of it", "files.go", "entry(record.Stat, nil) // writing", "// writing"},
	{"environment read through /proc", "syscalls.go", `sp.proc.Env(record.EnvRead{Name: "*", Value: "unknown: read through /proc"})`, "_ = sp"},
	{"the dynamic loader", "exec.go", "t.file(sp, sp.tgid, record.Exec, interp, true)", "_ = interp"},
	{"the script that was started", "exec.go", "sp.proc.File(script.f, script.sum)", "_ = script"},
	{"files the caller handed over", "exec.go", "t.openFiles(sp) // what", "// what"},
	{"mapped files at a mark", "openfiles.go", `t.held(sp, name, "")`, "_ = name"},
	{"files open for reading and writing at a mark", "openfiles.go", "flags&syscall.O_ACCMODE == syscall.O_WRONLY", "flags&syscall.O_ACCMODE != syscall.O_RDONLY"},
	{"a link out of /proc, /sys, /dev or an ignored folder", "files.go", "return under(f.Path) && (len(f.Links) == 0 || under(f.Real))", "return under(f.Path)"},
	{"a name that ends with a slash", "walk/walk.go", "if strings.HasSuffix(name, \"/\") {", "if false {"},
	{"a removed file stays made", "syscalls.go", "if err == nil && !f.Missing {\n\t\t\tt.made.forget(f.Real)\n\t\t}", "_ = f"},
	{"a file renamed over a made one stays made", "syscalls.go", "\tt.made.forget(dst.Real)\n", ""},
	{"listeners of ended processes stay", "conns.go", "n.listeners = slices.DeleteFunc(n.listeners, func(l listener) bool { return l.sp == sp })", "_ = sp"},
	{"UDP counts as heard", "conns.go", "stream = typ != syscall.SOCK_DGRAM", "stream = typ >= 0"},
	{"another machine with our port counts as heard", "conns.go", "l.ip.IsUnspecified() && ourHost(ip) &&", "l.ip.IsUnspecified() &&"},
	{"unknown kinds of sockets give no warning", "conns.go", `return nil, "", false, fmt.Errorf("socket family %d is not followed", family)`, `return nil, "", false, nil`},
	{"merged processes lose connections", "book/book.go", "\tto.Conns = append(to.Conns, from.Conns...)\n", ""},
	{"merged processes lose their environment", "book/book.go", "\tto.Env = append(to.Env, from.Env...)\n", ""},
	{"wrong place of g.syscallsp", "stacks.go", "= 104, 112, 144, 152", "= 136, 112, 144, 152"},
	{"wrong place of g.sched.lr", "stacks.go", "= 0, 8, 48, 56, 64, 88", "= 0, 8, 48, 56, 64, 80"},
	{"wrong place of g.m", "stacks.go", "= 0, 8, 48, 56, 64, 88", "= 0, 8, 40, 56, 64, 88"},
	{"a stack that is being moved is read like any other", "stacks.go", "moving := g.status", "moving := false && g.status"},
	{"the scheduler's stacks are not read", "stacks.go", "for p := range m {", "for p := range map[uint64]bool{} {"},
	{"a call that ends its function counts for the next one", "stacks.go", "s.code(w + bias - 1)", "s.code(w + bias)"},
	{"variables that the runtime asks for", "probes.go", `case "syscall.Getenv", "runtime.gogetenv":`, `case "syscall.Getenv":`},
	{"a recorder stopped by a signal says it finished", "record.go", `return fmt.Errorf("stopped by signal %s", *why)`, "t.done = true"},
	{"a missing record is not noticed", "../record/dir.go", "if rec.Seq != i {", "if false {"},
	{"a record of another version is read", "../record/record.go", "if rec.Version != Version {", "if false {"},
	{"call", "", "", "faccessat"}, {"call", "", "", "faccessat2"}, {"call", "", "", "statx"}, {"call", "", "", "openat2"},
	{"call", "", "", "execveat"}, {"call", "", "", "linkat"}, {"call", "", "", "truncate"}, {"call", "", "", "chdir"},
	{"call", "", "", "statfs"}, {"call", "", "", "getxattr"}, {"call", "", "", "sendmsg"}, {"call", "", "", "sendmmsg"},
	{"call", "", "", "io_uring_setup"}, {"call", "", "", "inotify_add_watch"}, {"call", "", "", "renameat2"},
}

// TestPlanted puts one mistake at a time into a copy of the recorder and runs the tests that were
// there before this review. It takes half an hour, so it must be asked for by name.
func TestPlanted(t *testing.T) {
	if f := flag.Lookup("test.run"); f == nil || f.Value.String() != "TestPlanted" {
		t.Skip("run it with -run TestPlanted")
	}
	root := copyOf(t)
	here := root + "/internal/trace/"
	for _, m := range mistakes {
		files := []string{here + m.file}
		if m.what == "call" {
			m.what = "the table does not have " + m.new
			files = []string{here + "sys_amd64.go", here + "sys_arm64.go"}
		}
		before := map[string][]byte{}
		for _, f := range files {
			b, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			before[f] = b
			after := strings.Replace(string(b), m.old, m.new, 1)
			if m.old == "" {
				after = regexp.MustCompile(`\d+:\s*\w+\("`+m.new+`"[^)]*\),`).ReplaceAllString(string(b), "")
			}
			if after == string(b) && m.old != m.new {
				t.Errorf("CAN NOT PLANT %s in %s", m.what, f)
			}
			os.WriteFile(f, []byte(after), 0o644)
		}
		t.Log(tryTests(root) + ": " + m.what)
		for f, b := range before {
			os.WriteFile(f, b, 0o644)
		}
	}
}

// TestPlantedNothing runs the same tests many times with no mistake, while other tests keep the
// machine busy. A failure here is a fault of the recorder or of a test that shows only sometimes.
func TestPlantedNothing(t *testing.T) {
	if f := flag.Lookup("test.run"); f == nil || !strings.Contains(f.Value.String(), "TestPlantedNothing") {
		t.Skip("run it with -run TestPlantedNothing")
	}
	root := copyOf(t)
	for i := range 70 {
		c := exec.Command("go", "test", "-count=1", "-timeout", "150s", "./internal/trace/...", "./internal/rule/...", "./internal/objects/...", "./internal/snap/...")
		c.Dir = root
		c.Env = slices.DeleteFunc(os.Environ(), func(s string) bool { return strings.HasPrefix(s, "REACH_") })
		if out, err := c.CombinedOutput(); err != nil {
			t.Errorf("round %d: %v\n%s", i, err, out[:min(len(out), 3000)])
		}
	}
}

// copyOf makes a copy of the repository without the tests of this review.
func copyOf(t *testing.T) string {
	root := filepath.Join(t.TempDir(), "copy")
	if out, err := exec.Command("cp", "-r", "../..", root).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	for _, name := range []string{"silent", "silent_files", "silent_other", "planted"} {
		if err := os.Remove(root + "/internal/trace/" + name + "_test.go"); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func tryTests(root string) string {
	build := exec.Command("go", "build", "-o", os.DevNull, "./cmd/reach")
	build.Dir = root
	if out, err := build.CombinedOutput(); err != nil {
		return "DOES NOT BUILD " + string(out)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	c := exec.CommandContext(ctx, "go", "test", "-count=1", "-timeout", "150s", "./internal/trace/...", "./internal/record/...", "./internal/rule/...")
	c.Dir = root
	c.WaitDelay = 5 * time.Second
	c.Env = slices.DeleteFunc(os.Environ(), func(s string) bool { return strings.HasPrefix(s, "REACH_") })
	out, err := c.CombinedOutput()
	if err == nil {
		return "NOT NOTICED"
	}
	var by []string
	for _, l := range regexp.MustCompile(`(?m)^--- FAIL: \S+|^panic: test timed out.*|^\tTest\S+ \(.*|.*can not run.*`).FindAllString(string(out), -1) {
		by = append(by, strings.TrimPrefix(strings.TrimSpace(l), "--- FAIL: "))
	}
	return "noticed by " + strings.Join(by, " ")
}
