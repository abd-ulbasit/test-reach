//go:build linux

package trace_test

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"

	"testreach/internal/record"
)

func TestSilentConnectionKeptAcrossMark(t *testing.T) {
	var opened atomic.Int32
	s := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, content) }))
	s.Config.ConnState = func(_ net.Conn, st http.ConnState) {
		if st == http.StateNew {
			opened.Add(1)
		}
	}
	s.Start()
	defer s.Close()
	r := watchGap(t).use("keepalive", s.URL)
	r.got(content + content)
	if opened.Load() != 1 {
		t.Fatalf("%d connections, the test needs one", opened.Load())
	}
	r.used("one").wantConn(t, s.Listener.Addr().String())
	r.used("two").wantConn(t, s.Listener.Addr().String())
}

func TestSilentPortGivenBack(t *testing.T) {
	r := watchGap(t)
	p := r.dir + "/addr"
	var addr string
	done := make(chan struct{})
	go func() {
		defer close(done)
		if addr = wait(p); addr != "" {
			outside(t, addr)
			os.WriteFile(p+".ready", nil, 0o644)
		}
	}()
	r.use("freeport", p)
	<-done
	r.used("n").wantConn(t, addr)
}

func TestSilentTypeList(t *testing.T) {
	r := watchGap(t)
	r.record([]string{"-name", "n"}, r.armed("typelist"))
	r.got("Field")
	u := r.used("n")
	if len(u.types) == 0 && len(u.warnings) == 0 {
		silent(t, "a type was found by its name, and there is neither the name nor a warning")
	}
}

func TestSilentSecondDoor(t *testing.T) {
	r := watchGap(t)
	r.record([]string{"-name", "n"}, r.armed("door"))
	r.got("2")
	rec := r.named("n")
	for _, p := range rec.Procs {
		for _, h := range append(p.Hit, rec.Programs[p.Program].NoTrap...) {
			if strings.HasPrefix(h, "main.twoDoors") {
				return
			}
		}
	}
	silent(t, "main.twoDoors ran and is not in the record. Warnings: %q", rec.Warnings)
}

func TestSilentUndumpable(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root may look at every process")
	}
	l := outside(t, "127.0.0.1:0")
	defer l.Close()
	watchGap(t).use("hidden", l.Addr().String()).used("n").wantConn(t, l.Addr().String())
}

func TestSilentClient(t *testing.T) {
	r := watchGap(t)
	p := r.dir + "/addr"
	go func() {
		if c, err := net.Dial("tcp", wait(p)); err == nil {
			io.WriteString(c, content)
			c.Close()
		}
	}()
	u := r.use("asked", p).used("n")
	if len(u.conns) == 0 && len(u.warnings) == 0 {
		silent(t, "a client that nobody recorded told the server what to do")
	}
}

// TestSilentCallsOutsideTheTable: the design says that a system call which the recorder does not
// understand is logged.
func TestSilentCallsOutsideTheTable(t *testing.T) {
	t.Run("chmod", func(t *testing.T) {
		r := watchGap(t)
		p := r.input()
		r.record([]string{"-name", "n"}, r.armed("silent"), "chmod", p)
		r.got("<nil>")
		u := r.used("n")
		for _, f := range u.files {
			if f.Real == p {
				return
			}
		}
		if len(u.warnings) == 0 {
			silent(t, "the program learned that %s is there", p)
		}
	})
	t.Run("msgget", func(t *testing.T) {
		r := watchGap(t)
		r.record([]string{"-name", "n"}, r.armed("silent"), "queue", "")
		r.got("true")
		exec.Command("ipcrm", "-Q", "0x7265").Run()
		if len(r.used("n").warnings) == 0 {
			silent(t, "a message queue was opened")
		}
	})
}

// TestSilentPipeFromOutside: what the caller of reach hands to the command.
func TestSilentPipeFromOutside(t *testing.T) {
	r := watchGap(t)
	out := r.dir + "/out"
	c := exec.Command(env(t, "REACH_BIN"), "record", "-o", out, "-name", "n", "--", "/bin/sh", "-c", "read x; echo result $x")
	c.Stdin = strings.NewReader(content + "\n")
	b, err := c.CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, b)
	}
	r.out = string(b)
	if r.recs, err = record.ReadDir(out); err != nil {
		t.Fatal(err)
	}
	r.got(content)
	if u := r.used("n"); len(u.warnings) == 0 {
		silent(t, "input came through a pipe from outside")
	}
}

// TestOtherDescriptors: what else the caller of reach has open does not reach the command.
func TestOtherDescriptors(t *testing.T) {
	r := newRun(t)
	from, to, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer from.Close()
	if _, err := to.WriteString(content + "\n"); err != nil {
		t.Fatal(err)
	}
	to.Close()
	out := r.dir + "/out"
	c := exec.Command(env(t, "REACH_BIN"), "record", "-o", out, "-name", "n", "--", "/bin/sh", "-c", "ls /proc/self/fd; read x <&9; echo result $x")
	c.ExtraFiles = slices.Repeat([]*os.File{from}, 7) // 3 to 9; the start helper uses 3 itself
	b, _ := c.CombinedOutput()
	if strings.Contains(string(b), content) {
		t.Errorf("the command read from a pipe that nobody recorded:\n%s", b)
	}
	if r.recs, err = record.ReadDir(out); err != nil {
		t.Fatal(err)
	}
	r.noWarnings()
}

// TestEscape: a child that asks not to be traced can not read anything.
func TestEscape(t *testing.T) {
	r := newRun(t)
	p := r.input()
	r.record([]string{"-name", "n"}, filepath.Join(env(t, "REACH_TD"), "silent"), "escape", p)
	r.got(fmt.Sprintf("child ended with %d", int(syscall.ENOSYS)))
}

// TestSilentCallerDuringStackCheck: a function that called another one is running, in whatever
// state the callee is. On ARM a callee that finds its stack too small, or that is asked to stop,
// calls runtime.morestack, and for a moment only register R3 says who called it. Seen: a thread at
// the first instruction of runtime.morestack, R3 in main.caller1, R30 in main.callee.
func TestSilentCallerDuringStackCheck(t *testing.T) {
	r := newRun(t)
	r.record(nil, r.armed("silent"), "caller", "")
	r.got("true")
	r.noWarnings()
	missing := map[string]int{}
	for _, rec := range r.recs[1:801] {
		live := r.one(rec, "silent").Live
		for _, f := range []string{"main.caller0", "main.caller1", "main.sleeper"} {
			if !slices.Contains(live, f) {
				missing[f]++
			}
		}
	}
	if len(missing) > 0 {
		silent(t, "functions that ran all the time are missing at some of 800 marks: %v", missing)
	}
}

func TestSuspendedIterator(t *testing.T) {
	r := newRun(t)
	r.record(nil, r.armed("silent"), "suspended", "")
	r.noWarnings()
	r.got("1")
	want(t, "live", r.one(r.named("one"), "silent").Live, "main.numbers", "main.suspended")
}

func buildWith(t *testing.T, cgo, out, prog string, args ...string) {
	t.Helper()
	c := exec.Command("go", append(append([]string{"build", "-o", out}, args...), "./"+prog)...)
	c.Dir, c.Env = "testdata", append(os.Environ(), "CGO_ENABLED="+cgo)
	if b, err := c.CombinedOutput(); err != nil {
		t.Fatalf("build %s: %v\n%s", prog, err, b)
	}
}

// recordBuilt arms and records a program that the test built itself.
func (r *run) recordBuilt(prog string) *run {
	r.t.Helper()
	armed := r.dir + "/" + filepath.Base(prog) + "-armed"
	if b, err := exec.Command(env(r.t, "REACH_BIN"), "arm", prog, "-o", armed).CombinedOutput(); err != nil {
		r.t.Fatalf("arm: %v\n%s", err, b)
	}
	return r.record(nil, armed)
}

func TestSilentCode(t *testing.T) {
	if _, err := exec.LookPath("gcc"); err != nil {
		t.Skip(err)
	}
	r := watchGap(t)
	buildWith(t, "1", r.dir+"/cenv", "cenv")
	r.recordBuilt(r.dir + "/cenv")
	r.got("c")
	r.noWarnings()
	want(t, "live through C", r.one(r.named("three"), "cenv-armed").Live, "main.goOuter", "main.goInner")
	for _, e := range r.used("one").env {
		if e.Name == "CHILD_VAR" || e.Name == "*" {
			return
		}
	}
	silent(t, "C code asked for CHILD_VAR: %+v", r.used("one").env)
}

// TestBuiltWithProfile: seen in one of twelve runs is that the compiler copied runtime.funcline1 into its
// callers, and that the recorder then missed who asked for a line number.
func TestBuiltWithProfile(t *testing.T) {
	r := newRun(t)
	plain, prof, fast := r.dir+"/plain", r.dir+"/prof", r.dir+"/fast"
	buildWith(t, "0", plain, "pgo")
	r.recordBuilt(plain)
	r.noWarnings()
	want(t, "lines", r.one(r.recs[0], "plain-armed").Lines, "main.whereAmI")
	if b, err := exec.Command(plain, prof).CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, b)
	}
	buildWith(t, "0", fast, "pgo", "-pgo="+prof)
	b, err := exec.Command(env(t, "REACH_BIN"), "arm", fast, "-o", fast+"-armed").CombinedOutput()
	if err == nil || !strings.Contains(string(b), "-pgo=off") {
		t.Errorf("armed a program that was built with a profile: %v\n%s", err, b)
	}
}
