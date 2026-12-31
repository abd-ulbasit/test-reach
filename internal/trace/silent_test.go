//go:build linux

package trace_test

import (
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"testreach/internal/record"
)

// These tests ask one question about many ways to use an input: does the record hold it, or at
// least a warning? An input with neither is the one mistake that makes reach skip a test that
// should run.

const content = "the-content"

// knownGaps are the omissions that this review proved and that nobody has repaired. Each of these
// tests shows its gap and is then skipped, so a green run does NOT mean that they are closed. A
// test whose gap is gone fails until its line is taken out here.
var knownGaps = map[string]bool{
	"TestSilentReopenThroughProc/reopen":    true,
	"TestSilentReopenThroughProc/root":      true,
	"TestSilentReopenThroughProc/cwd":       true,
	"TestSilentOpenInRoot":                  true,
	"TestSilentFailedCreate/exclusive":      true,
	"TestSilentFailedCreate/lockfile":       true,
	"TestSilentFailedCreate/mv_-n":          true,
	"TestSilentWrittenByOutsider":           true,
	"TestSilentReplacedWhileHeld":           true,
	"TestSilentDaemon/fork":                 true,
	"TestSilentDaemon/start_script":         true,
	"TestSilentDaemonProgram":               true,
	"TestSilentWatch/told":                  true,
	"TestSilentWatch/toldlater":             true,
	"TestSilentPassedDescriptor":            true,
	"TestSilentHeldLink":                    true,
	"TestSilentSharedMemoryFile":            true,
	"TestSilentProgramInRenamedFolder":      true,
	"TestSilentConnectionKeptAcrossMark":    true,
	"TestSilentPortGivenBack":               true,
	"TestSilentUndumpable":                  true,
	"TestSilentClient":                      true,
	"TestSilentPipeFromOutside":             true,
	"TestSilentTypeList":                    true,
	"TestSilentSecondDoor":                  true,
	"TestSilentCallerDuringStackCheck":      true, // on ARM, and only now and then
	"TestSilentCode":                        true,
	"TestSilentCallsOutsideTheTable/chmod":  true,
	"TestSilentCallsOutsideTheTable/msgget": true,
}

// silent reports an omission without a warning.
func silent(t *testing.T, format string, args ...any) {
	t.Helper()
	msg := "SILENT: " + fmt.Sprintf(format, args...)
	if knownGaps[t.Name()] {
		t.Skip("KNOWN GAP, NOT REPAIRED. " + msg)
	}
	t.Error(msg)
}

// watchGap is newRun for a test in the list.
func watchGap(t *testing.T) *run {
	t.Cleanup(func() {
		if knownGaps[t.Name()] && !t.Skipped() && !t.Failed() {
			t.Errorf("this gap is closed: take %s out of knownGaps", t.Name())
		}
	})
	return newRun(t)
}

// used puts together what the rule counts for the last record with a name: that record, the
// set-up, and for each process in it the record in which it was born.
type used struct {
	files    []record.File
	conns    []record.Conn
	env      []record.EnvRead
	types    []string
	warnings []string
}

func (r *run) used(name string) (u used) {
	r.t.Helper()
	add := func(rec *record.Record, only int) {
		u.warnings = append(u.warnings, rec.Warnings...)
		for _, p := range rec.Procs {
			if only == 0 || p.ID == only {
				u.files, u.conns = append(u.files, p.Files...), append(u.conns, p.Conns...)
				u.env, u.types = append(u.env, p.Env...), append(u.types, p.Types...)
			}
		}
	}
	rec := r.named(name)
	add(rec, 0)
	for _, s := range r.recs {
		if s.Setup && s != rec {
			add(s, 0)
		}
	}
	for _, p := range rec.Procs {
		if p.Born < rec.Seq {
			add(r.recs[p.Born], p.ID)
		}
	}
	return u
}

// silent runs one way of the program and checks that it really got the input.
func (r *run) use(way, arg string) *run {
	r.t.Helper()
	r.record([]string{"-name", "n"}, r.armed("silent"), way, arg)
	r.got(content)
	return r
}

func (r *run) got(text string) {
	r.t.Helper()
	if !strings.Contains(r.out, "result "+text) {
		r.t.Fatalf("the program did not use the input: %s", r.out)
	}
}

// input makes a file that was there before the recording.
func (r *run) input() string {
	p := r.dir + "/in/conf"
	os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		r.t.Fatal(err)
	}
	return p
}

// wantFile fails if nothing tells that the content of path was used.
func (u used) wantFile(t *testing.T, path string) {
	t.Helper()
	var near []string
	for _, f := range u.files {
		if f.Op == record.Open && f.Real == path && f.SHA256 != "" && !f.Made && !f.Missing {
			return
		}
		if strings.Contains(f.Path, filepath.Base(path)) {
			near = append(near, fmt.Sprintf("%+v", f))
		}
	}
	if len(u.warnings) == 0 {
		silent(t, "the content of %s was used, the record does not say so, and there is no warning.\nIt has: %s", path, strings.Join(near, "\n        "))
	}
}

func (u used) wantConn(t *testing.T, addr string) {
	t.Helper()
	for _, c := range u.conns {
		if c.Addr == addr && !c.Recorded {
			return
		}
	}
	if len(u.warnings) == 0 {
		silent(t, "a server that nobody recorded was used at %s, and there is no warning. Connections: %+v", addr, u.conns)
	}
}

// outside is a server that nobody records. It says its line and hangs up.
func outside(t *testing.T, addr string) net.Listener {
	l, err := net.Listen("tcp", addr)
	if err != nil {
		t.Error(err)
		return nil
	}
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			io.WriteString(c, content)
			c.Close()
		}
	}()
	return l
}

// wait reads a file as soon as it is there.
func wait(p string) string {
	for range 3000 {
		if b, err := os.ReadFile(p); err == nil {
			return string(b)
		}
		time.Sleep(10 * time.Millisecond)
	}
	return ""
}
