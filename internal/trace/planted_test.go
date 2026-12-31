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
	"strconv"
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
	{"files the caller handed over", "exec.go", "t.openFiles(sp, sp.tgid == t.root)", "_ = sp"},
	{"mapped files at a mark", "openfiles.go", `t.held(sp, name, "")`, "_ = name"},
	{"files open for reading and writing at a mark", "openfiles.go", "flags&syscall.O_ACCMODE == syscall.O_WRONLY", "flags&syscall.O_ACCMODE != syscall.O_RDONLY"},
	{"a link out of /proc, /sys, /dev or an ignored folder", "files.go", "return under(f.Path) && under(f.Real)", "return under(f.Path)"},
	// No test can notice this one. The slash leaves an empty part behind the last name, so the walk
	// never takes that name for the last one and follows its link without this line.
	{"a name that ends with a slash", "walk/walk.go", "if strings.HasSuffix(name, \"/\") {", "if false {"},
	{"a removed file stays made", "syscalls.go", "\t\t\tt.made.forget(f.Real)\n", ""},
	{"a file renamed over a made one stays made", "files.go", "\tm.forget(to)\n", ""},
	{"UDP counts as heard", "conns.go", "stream = typ != syscall.SOCK_DGRAM", "stream = typ >= 0"},
	{"another machine with our port counts as heard", "conns.go", "if stream && ourHost(ip) {", "if stream {"},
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
	// The repairs of commit a689356.
	{"links in /proc are not followed", "walk/walk.go", "last && !followLast {", "last && !followLast || strings.HasPrefix(next, \"/proc/\") {"},
	{"handles in /proc are noted as links", "walk/walk.go", "if handle(next) {", "if handle(\"\") {"},
	{"only the program link in /proc is a handle", "walk/walk.go", `case "cwd", "root", "exe":`, `case "exe":`},
	{"handles of a thread are not known", "walk/walk.go", "own = own[2:]", "_ = own"},
	{"a deleted file behind a handle is there", "walk/walk.go", "true\n\t\t\t\treturn res, nil", "false\n\t\t\t\treturn res, nil"},
	{"a pipe behind a handle is followed", "walk/walk.go", "if !path.IsAbs(target) { // a pipe", "if target == \"\" { // a pipe"},
	{"a file asked for by a handle keeps the handle as its name", "files.go", "if system(name) && !system(f.Real) {", "if false {"},
	{"links inside /proc are kept", "files.go", "if !system(l.Path) {", "if true {"},
	{"shared memory counts as the kernel's", "files.go", ` && !within(p, "/dev/shm")`, ""},
	{"a refused create is counted as made", "syscalls.go", "f.Op = record.Stat\n\t} else {", "t.made[f.Real] = true\n\t} else {"},
	{"a refused exclusive open leaves no entry", "files.go", "entry(record.Stat, nil) // the call is refused", "// the call is refused"},
	{"a refused rename or link counts as done", "syscalls.go", "dst.Op = record.Stat // refused", "_ = dst // refused"},
	{"exchanged names give no warning", "syscalls.go", "if flags&exchange != 0 {", "if false && flags&exchange != 0 {"},
	{"a removed file that is held is not known as made", "syscalls.go", "t.gone[inodeOf(res.Info)] = f.Made", "_ = res"},
	{"a file renamed over is not known as made", "syscalls.go", "t.gone[inodeOf(res.Info)] = dst.Made", "_ = res"},
	{"a deleted file that is held is never one the run made", "openfiles.go", "f.Made = err == nil && t.gone[inodeOf(info)]", "f.Made = f.Made && err == nil"},
	{"a deleted file that is held is always one the run made", "openfiles.go", "f.Made = err == nil && t.gone[inodeOf(info)]", "f.Made = err == nil"},
	{"links of a held file are dropped", "openfiles.go", "for _, g := range t.through[real] {", "for _, g := range map[string]record.File{} {"},
	{"a watched folder does not count as listed", "syscalls.go", "if err == nil && !f.Missing && res.Info.IsDir() {", "if false && err == nil && !f.Missing && res.Info.IsDir() {"},
	{"a watch is forgotten at once", "syscalls.go", "sp.watched[name] = true", "_ = sp"},
	{"a watch is not carried over a mark", "openfiles.go", "t.watch(sp, sp.tgid, name)", "_ = name"},
	{"a forked child forgets what is watched", "events.go", "maps.Copy(sp.watched, from.watched)", "maps.Copy(sp.watched, sp.watched)"},
	{"a started program forgets what is watched", "exec.go", "maps.Copy(sp.watched, old.watched)", "maps.Copy(sp.watched, sp.watched)"},
	{"connections are not carried over a mark", "book/book.go", "if p.conns == nil {", "if true {"},
	{"connections are not inherited", "book/book.go", "p.conns[c] = true\n\t}\n\tfor w", "_ = c\n\t}\n\tfor w"},
	{"a listener is known by its address only", "listeners.go", "if err != nil || !n.sockets[ino] {", "if err != nil || !n.sockets[ino] && ino == 0 {"},
	{"a listener without a file is known by its name only", "listeners.go", "if !n.sockets[ino] {", "if !n.sockets[ino] && ino == 0 {"},
	{"any listener stands for the one of a socket file", "listeners.go", "return listens && ino == want", "return listens || ino == want"},
	{"a socket that does not listen is taken for a listener", "listeners.go", "flags&acceptsConnections != 0", "flags|acceptsConnections != 0"},
	{"a listener on all addresses takes nothing", "listeners.go", "return at.IsUnspecified() || ip.IsUnspecified() || at.Equal(ip)", "return at.Equal(ip)"},
	{"a listener on any port takes the connection", "listeners.go", "if strconv.FormatUint(n, 10) != port {", "if strconv.FormatUint(n, 10) != port && port == \"\" {"},
	{"the bytes of an address are read in the wrong order", "listeners.go", "slices.Reverse(b[i : i+4])", "slices.Reverse(b[i:i])"},
	{"a listener that can not be read takes nothing", "listeners.go", "len(b) != 4 && len(b) != 16 {\n\t\treturn true", "len(b) != 4 && len(b) != 16 {\n\t\treturn false"},
	{"refused is not asked", "conns.go", "who == nobody && refused(tid, ip, addr)", "who == nobody"},
	{"every try counts as refused", "listeners.go", "return errors.Is(err, syscall.ECONNREFUSED)", "return errors.Is(err, syscall.ECONNREFUSED) || true"},
	{"a missing socket file is dropped", "conns.go", "t.note(sp, f, nil)\n\t\t}\n\t\treturn nil", "_ = f\n\t\t}\n\t\treturn nil"},
	{"a relative socket name is left as it is, at a connect", "conns.go", "addr = cwdJoin(tid, addr)\n\t\tc.Addr = addr", "_ = addr"},
	{"a relative socket name is left as it is, at a listen", "conns.go", "bound = cwdJoin(tid, bound)", "_ = bound"},
	{"an unknown system call is allowed by the filter", "seccomp.go", "return append(p, ret(retTrace))", "return append(p, ret(retAllow))"},
	{"no warning for an unknown system call", "syscalls.go", `sp.proc.Stick("used system call %d, which is not followed", nr)`, "_ = nr"},
	{"the harmless list is one number too wide", "sys.go", "{440, 441}", "{440, 442}"},
	{"the parent's number is not written", "book/book.go", "out.Parent = p.parent.id", "_ = out"},
	{"merged processes keep one parent", "book/book.go", "\tto.Parent = 0", "\t_ = to"},
	{"ancestors are merged with others", "book/book.go", "!needed[p] {", "needed != nil {"},
	{"only the parent is an ancestor that is kept", "book/book.go", "q = q.parent {", "q = nil {"},
	{"C code does not count as reading the environment", "exec.go", `sp.proc.Env(record.EnvRead{Name: "*", Value: "unknown: C code may ask for any variable"})`, "_ = sp"},
	{"the list of types leaves no entry", "probes.go", `sp.proc.Type("*")`, "_ = sp"},
	{"a lookup by name counts as reading the list of types", "probes.go", "\"reflect.typesByString\") {\n\t\treturn", "\"reflect.typesByString\") {\n"},
	// Only x86 can notice this one: on ARM the way back is in a register, and the line is not run.
	{"the way back is not read from the stack", "probes.go", "from, _ = load(sp.mem, c.SP)", "from = 0"},
	{"registers are not read while a stack grows", "stacks.go", "if interrupted || s.growing(c.PC) {", "if interrupted {"},
	{"a huge list of goroutines is read as none", "stacks.go", "if n > 1<<22 {", "if n > 1<<22 {\n\t\treturn nil, nil\n\t}\n\tif false {"},
	{"the folders that were left out are not written", "book/book.go", "Ignored: b.begin.Ignored,", ""},
	{"the folders that were left out are not handed on", "record.go", "Ignored: o.Ignore}", "}"},
	{"no warning for a pipe from outside", "openfiles.go", "case start: //", "case false: //"},
	{"every process counts as ended", "tracer.go", "return err != nil\n}", "return err == nil || err != nil\n}"},
	{"call", "", "", "setxattr"}, {"call", "", "", "lsetxattr"}, {"call", "", "", "listxattr"}, {"call", "", "", "removexattr"},
	{"call", "", "", "mknodat"}, {"call", "", "", "fchmodat"}, {"call", "", "", "fchmodat2"}, {"call", "", "", "fchownat"},
	{"call", "", "", "utimensat"},
	// What main added after that.
	{"other open files of the caller reach the command", "launch.go", "sysCloseRange, 3,", "sysCloseRange, 10,"},
	{"a program built with a profile is armed", "arm/arm.go", "if slices.ContainsFunc(info.Settings,", "if false && slices.ContainsFunc(info.Settings,"},
	{"a file that gets a second name is not counted as read", "syscalls.go", "return t.leaves(sp, tid, from)", "return nil"},
	{"no warning for a renamed folder from before the run", "syscalls.go", "if !f.Missing && res.Info.IsDir() {", "if !f.Missing && res.Info.IsDir() && f.Path == \"\" {"},
	// Children of a killed parent (303e815).
	{"no look for orphans after a thread is gone", "events.go", "t.drop(tid)\n\t\tt.adoptOrphans()", "t.drop(tid)"},
	{"no look for orphans after a stop of an unknown thread", "events.go", "t.early[tid] = ws\n\t\t\tt.adoptOrphans()", "t.early[tid] = ws"},
	{"an orphan is taken in without a warning", "orphan.go", `sp.proc.Stick("its parent was killed while it started this process: what it had done to it is unknown")`, "_ = sp.proc"},
	{"an orphan is taken in and stays stopped", "orphan.go", "t.handle(pid, first)", "_ = first"},
	{"a child of a living parent is an orphan too", "orphan.go", "if ok && t.threads[int(parent)] == nil {", "if ok && (t.threads[int(parent)] == nil || true) {"},
	{"no warning for a process that was never reported", "record.go", `t.warn("process %d was never reported by its parent: it did not run", pid)`, "_ = pid"},
	{"a mark does not wait for a report", "mark.go", "if len(t.unreported()) > 0 && time.Since(m.stopAt) < stopLimit {", "if false && len(t.unreported()) > 0 && time.Since(m.stopAt) < stopLimit {"},
	{"the end waits for a report for ever", "orphan.go", "&& time.Since(t.doneAt) < stopLimit", "&& (time.Since(t.doneAt) < stopLimit || true)"},
}

// TestPlanted puts one mistake at a time into a copy of the recorder and runs its tests. It takes
// most of an hour, so it must be asked for by name. With SHARD=1 or SHARD=2 it takes every other
// mistake, so that two machines share the list.
func TestPlanted(t *testing.T) {
	if f := flag.Lookup("test.run"); f == nil || f.Value.String() != "TestPlanted" {
		t.Skip("run it with -run TestPlanted")
	}
	root := copyOf(t)
	here := root + "/internal/trace/"
	shard, _ := strconv.Atoi(os.Getenv("SHARD"))
	for i, m := range mistakes {
		// Every shard checks first that the tests pass with nothing planted.
		if i > 0 && shard > 0 && i%2 != shard-1 {
			continue
		}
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
		start := time.Now()
		result := tryTests(root)
		t.Logf("%s: %s (%s)", result, m.what, time.Since(start).Round(time.Second))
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

// copyOf makes a copy of the repository without this file.
func copyOf(t *testing.T) string {
	root := filepath.Join(t.TempDir(), "copy")
	if out, err := exec.Command("cp", "-r", "../..", root).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	if err := os.Remove(root + "/internal/trace/planted_test.go"); err != nil {
		t.Fatal(err)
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
	c := exec.CommandContext(ctx, "go", "test", "-failfast", "-count=1", "-timeout", "150s", "./internal/trace/...", "./internal/record/...", "./internal/rule/...")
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
