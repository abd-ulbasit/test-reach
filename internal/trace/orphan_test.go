//go:build linux && (arm64 || amd64)

package trace

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"testreach/internal/record"
)

const killedParent, otherParent, neverReported = "its parent was killed", "as the child of another one", "never reported by its parent"

// family is a shell and the program it is starting, both stopped: the parent as it reports the
// birth, the child before its first instruction. The recorder has seen neither.
type family struct {
	*tracer
	t             *testing.T
	parent, child int
	birth, first  syscall.WaitStatus
	made          string // a file the child makes when it runs
}

func newFamily(t *testing.T) *family {
	runtime.LockOSThread()
	t.Cleanup(runtime.UnlockOSThread)
	dir := t.TempDir()
	tr, done, err := prepare(Options{Dir: filepath.Join(dir, "out"), Argv: []string{"sh"}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(done)
	f := &family{tracer: tr, t: t, made: filepath.Join(dir, "made")}
	c := exec.Command("/bin/sh", "-c", `read go; (echo x >"$0") & wait`, f.made)
	in, err := c.StdinPipe()
	if err == nil {
		err = c.Start()
	}
	if err != nil {
		t.Fatal(err)
	}
	f.parent = c.Process.Pid
	const opts = syscall.PTRACE_O_TRACECLONE | syscall.PTRACE_O_TRACEFORK | syscall.PTRACE_O_TRACEVFORK | oExitKill
	if err := ptrace(ptraceSeize, f.parent, 0, opts); err != nil {
		t.Fatalf("attach: %v", err)
	}
	t.Cleanup(func() {
		for _, pid := range []int{f.parent, f.child} {
			syscall.Kill(pid, syscall.SIGKILL)
			syscall.Wait4(pid, nil, syscall.WALL, nil)
		}
	})
	sp := f.newSpace(f.parent)
	sp.proc = f.book.Start("", "/bin/sh", "", nil)
	f.threads[f.parent] = &thread{tid: f.parent, sp: sp, ready: true}
	in.Write([]byte("go\n"))
	for f.birth>>16 == 0 {
		f.birth = f.wait(f.parent)
		if f.birth>>16 == 0 {
			f.handle(f.parent, f.birth)
		}
	}
	if f.child, err = eventMsg(f.parent); err != nil {
		t.Fatal(err)
	}
	f.first = f.wait(f.child)
	return f
}

func (f *family) wait(pid int) syscall.WaitStatus {
	f.t.Helper()
	var ws syscall.WaitStatus
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(time.Millisecond) {
		if got, err := syscall.Wait4(pid, &ws, syscall.WALL|syscall.WNOHANG, nil); err != nil {
			f.t.Fatalf("wait for %d: %v", pid, err)
		} else if got == pid {
			return ws
		}
	}
	f.t.Fatalf("process %d does not go on", pid)
	return ws
}

func (f *family) untilEnd(pid int) {
	f.t.Helper()
	for {
		ws := f.wait(pid)
		f.handle(pid, ws)
		if ws.Exited() || ws.Signaled() {
			return
		}
	}
}

func (f *family) warnings() []string {
	return f.book.Cut("x", record.Pass, false, 0).Warnings
}

func has(warnings []string, text string) bool {
	return slices.ContainsFunc(warnings, func(w string) bool { return strings.Contains(w, text) })
}

func (f *family) ran() {
	f.t.Helper()
	if b, err := os.ReadFile(f.made); err != nil || string(b) != "x\n" {
		f.t.Errorf("the child did not do its work: %q %v", b, err)
	}
}

// For: a child that stays stopped when its parent was killed before it could report it, whichever
// of the two is seen first, and one that goes on without a warning.
func TestOrphanGoesOnWithAWarning(t *testing.T) {
	for _, childFirst := range []bool{true, false} {
		f := newFamily(t)
		if childFirst {
			f.handle(f.child, f.first)
		}
		syscall.Kill(f.parent, syscall.SIGKILL)
		f.handle(f.parent, f.wait(f.parent))
		if !childFirst {
			f.handle(f.child, f.first)
		}
		f.untilEnd(f.child)
		f.ran()
		if w := f.warnings(); !has(w, killedParent) {
			t.Errorf("child first %v: warnings %q", childFirst, w)
		}
	}
}

// For: a child that is taken for an orphan while its parent is alive and about to report it. Every
// test that starts a program would then have a warning.
func TestReportedChildIsNoOrphan(t *testing.T) {
	for _, childFirst := range []bool{true, false} {
		f := newFamily(t)
		if childFirst {
			f.handle(f.child, f.first)
			if len(f.unreported()) != 1 || f.threads[f.child] != nil {
				t.Errorf("the child does not wait for the report")
			}
		}
		f.handle(f.parent, f.birth)
		if !childFirst {
			f.handle(f.child, f.first)
		}
		f.untilEnd(f.child)
		f.untilEnd(f.parent)
		f.ran()
		if w := f.warnings(); has(w, killedParent) || has(w, otherParent) || has(w, neverReported) {
			t.Errorf("child first %v: warnings %q", childFirst, w)
		}
	}
}

// For: a program that starts a child on behalf of its own parent, as container tools do. The child
// was taken in already when the report comes, and must not be taken in twice.
func TestReportAfterAdoption(t *testing.T) {
	f := newFamily(t)
	f.early[f.child] = f.first
	f.adopt(f.child)
	mine := f.threads[f.child]
	f.handle(f.parent, f.birth)
	if f.threads[f.child] != mine {
		t.Error("the child was taken in twice")
	}
	f.untilEnd(f.child)
	f.untilEnd(f.parent)
	f.ran()
	if w := f.warnings(); !has(w, killedParent) || !has(w, otherParent) {
		t.Errorf("warnings %q", w)
	}
}

// For: a record that is written while a process waits for a report, and does not say so. A mark
// waits for it as long as for a thread that does not stop.
func TestUnreportedProcessIsAWarning(t *testing.T) {
	f := newFamily(t)
	f.handle(f.child, f.first)
	reply := make(chan Reply, 1)
	f.marker.queue = []*markRequest{{Request: Request{Name: "one"}, reply: reply}}
	f.marker.stopping, f.marker.stopAt = true, time.Now()
	if err := f.progressMark(); err != nil || len(f.marker.queue) != 1 {
		t.Fatalf("the mark did not wait: %v", err)
	}
	f.marker.stopAt = time.Now().Add(-2 * stopLimit)
	if err := f.progressMark(); err != nil || len(f.marker.queue) != 0 {
		t.Fatalf("the mark waits for ever: %v", err)
	}
	if err := os.Remove(filepath.Join(f.opts.Dir, record.IncompleteFile)); err != nil {
		t.Fatal(err)
	}
	recs, err := record.ReadDir(f.opts.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(recs) != 1 || !has(recs[0].Warnings, neverReported) {
		t.Errorf("records %+v", recs)
	}
}

// For: a last record with a warning because the command ended in the moment between the two, and a
// recorder that never ends.
func TestTheEndWaitsForAReport(t *testing.T) {
	f := newFamily(t)
	if !f.unfinished() {
		t.Error("finished before the command ended")
	}
	f.done, f.doneAt = true, time.Now()
	if f.unfinished() {
		t.Error("not finished, though nobody waits")
	}
	f.handle(f.child, f.first)
	if !f.unfinished() {
		t.Error("finished while a process waits for its parent's report")
	}
	f.doneAt = time.Now().Add(-2 * stopLimit)
	if f.unfinished() {
		t.Error("waits for ever")
	}
}
