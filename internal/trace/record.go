//go:build linux && (arm64 || amd64)

package trace

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"testreach/internal/record"
	"testreach/internal/trace/book"
)

// Record runs the command under the recorder and writes the records. It returns the
// command's exit code.
func Record(o Options) (int, error) {
	// The kernel only takes ptrace requests from the thread that attached.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	t, cleanup, err := prepare(o)
	if err != nil {
		return 0, fmt.Errorf("record into %s: %w", o.Dir, err)
	}
	defer cleanup()
	if err := t.run(); err != nil {
		t.killAll()
		return 0, fmt.Errorf("record into %s: %w", o.Dir, err)
	}
	return t.rootExit, nil
}

func prepare(o Options) (*tracer, func(), error) {
	if len(o.Argv) == 0 {
		return nil, nil, fmt.Errorf("no command")
	}
	if err := os.MkdirAll(o.Dir, 0o755); err != nil {
		return nil, nil, err
	}
	if old, _ := filepath.Glob(filepath.Join(o.Dir, "[0-9]*.json")); len(old) > 0 {
		return nil, nil, fmt.Errorf("the folder already holds records")
	}
	err := os.WriteFile(filepath.Join(o.Dir, record.IncompleteFile), []byte("the recorder did not finish\n"), 0o644)
	if err != nil {
		return nil, nil, err
	}
	// Not in TMPDIR: that folder belongs to the tests, which may not have made it yet, and may
	// empty it at any time.
	tmp, err := os.MkdirTemp("/tmp", "reach")
	if err != nil {
		return nil, nil, err
	}
	var id [8]byte
	if _, err := rand.Read(id[:]); err != nil {
		return nil, nil, err
	}
	begin := book.Begin{Env: hashes(os.Environ()), Ignored: o.Ignore}
	if o.Source != "" {
		if begin.Root, begin.Commit, err = version(o.Source); err != nil {
			return nil, nil, err
		}
	}
	t := &tracer{opts: o, sock: filepath.Join(tmp, "s"), book: book.New(hex.EncodeToString(id[:]), begin),
		threads: map[int]*thread{}, early: map[int]syscall.WaitStatus{}, programs: map[string]*program{},
		files: newFiles(), made: made{}, written: made{}, net: network{sockets: map[uint64]bool{}, files: map[inode]uint64{}},
		gone: map[inode]bool{}, through: map[string]map[string]record.File{}}
	self, err := os.Executable()
	if err == nil {
		t.self, err = identify(self)
	}
	if err != nil {
		return nil, nil, err
	}
	return t, func() { os.RemoveAll(tmp) }, nil
}

// version says which source tree the tests will see. A snapshot names its version the same way.
func version(dir string) (root, commit string, err error) {
	git := func(args ...string) string {
		out, failed := exec.Command("git", append([]string{"-C", dir}, args...)...).Output()
		if failed != nil && err == nil {
			err = fmt.Errorf("finding the version of the source in %s: git %s: %w", dir, args[0], failed)
		}
		return strings.TrimSuffix(string(out), "\n")
	}
	root, commit = git("rev-parse", "--show-toplevel"), git("rev-parse", "HEAD")
	if git("status", "--porcelain") != "" {
		commit += record.Edited
	}
	return root, commit, err
}

// hashes keeps no values: a recording may be published, and an environment may hold secrets.
func hashes(env []string) map[string]string {
	out := map[string]string{}
	for _, kv := range env {
		name, value, _ := strings.Cut(kv, "=")
		if _, twice := out[name]; !twice { // programs see the first one
			out[name] = hash([]byte(value))
		}
	}
	return out
}

// run is the loop. It waits for the programs on the thread that attached to them: handing
// each stop from another goroutine to this one cost about 15 ms. Marks and signals reach
// the loop through the bell, a child that stops itself when rung.
func (t *tracer) run() error {
	bell, err := startBell()
	if err != nil {
		return err
	}
	defer bell.close()
	abort := make(chan os.Signal, 4)
	signal.Notify(abort, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
	defer signal.Stop(abort)
	stop, err := t.marker.listen(t.sock, bell.ring)
	if err != nil {
		return err
	}
	defer stop()
	aborted := bell.watch(abort, &t.marker.pending)
	pid, err := launch(t.opts.Argv, append(os.Environ(), SockEnv+"="+t.sock))
	if err != nil {
		return err
	}
	t.root = pid
	sp := t.newSpace(pid) // the helper: not recorded until it execs
	t.threads[pid] = &thread{tid: pid, sp: sp, ready: true}
	t.marker.since = time.Now()
	for t.unfinished() {
		if t.done { // maybe nothing happens any more that wakes us
			time.Sleep(time.Millisecond)
			bell.ring()
		}
		var ws syscall.WaitStatus
		tid, err := syscall.Wait4(-1, &ws, syscall.WALL|syscall.WUNTRACED, nil)
		switch {
		case err == syscall.EINTR:
			continue
		case err != nil:
			return fmt.Errorf("lost the command: wait: %w", err)
		case tid == bell.pid:
			if !ws.Stopped() {
				return fmt.Errorf("the recorder's own helper ended")
			}
			syscall.Kill(bell.pid, syscall.SIGCONT)
		default:
			t.handle(tid, ws)
		}
		if why := aborted.Load(); why != nil {
			return fmt.Errorf("stopped by signal %s", *why)
		}
		t.marker.take()
		if err := t.progressMark(); err != nil {
			return err
		}
	}
	return t.finish()
}

// finish writes the last record and ends what is still running.
func (t *tracer) finish() error {
	name, status, setup := t.opts.Name, record.Pass, false
	if t.rootExit != 0 {
		status = record.Fail
	}
	if t.book.Seq() > 0 {
		// What came after the last mark belongs to every test.
		name, setup = "", true
	}
	if err := t.cut(name, status, setup); err != nil {
		return err
	}
	t.killAll()
	t.marker.fail("the command ended")
	return os.Remove(filepath.Join(t.opts.Dir, record.IncompleteFile))
}

func (t *tracer) killAll() {
	for tid := range t.threads {
		syscall.Kill(tid, syscall.SIGKILL)
	}
}

// cut ends a record and writes it.
func (t *tracer) cut(name string, status record.Status, setup bool) error {
	for _, pid := range t.unreported() {
		t.warn("process %d was never reported by its parent: it did not run", pid)
	}
	return t.write(t.book.Cut(name, status, setup, time.Since(t.marker.since).Milliseconds()))
}

func (t *tracer) write(rec *record.Record) error {
	f, err := os.Create(filepath.Join(t.opts.Dir, fmt.Sprintf("%04d.json", rec.Seq)))
	if err != nil {
		return err
	}
	if err := rec.Write(f); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
