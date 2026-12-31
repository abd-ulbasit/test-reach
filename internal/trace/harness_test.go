//go:build linux

// These tests run the real reach binary on small programs. "go test ./internal/trace/..."
// builds both. scripts/trace-test.sh builds them on a Mac and runs the tests in a container,
// and then REACH_BIN is the reach binary and REACH_TD the folder of test programs.
package trace_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"testreach/internal/record"
)

type run struct {
	t    *testing.T
	dir  string // work folder
	recs []*record.Record
	out  string
}

func env(t *testing.T, name string) string {
	v := os.Getenv(name)
	if v == "" {
		t.Fatalf("%s is not set: TestMain should have set it", name)
	}
	return v
}

func newRun(t *testing.T) *run {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return &run{t: t, dir: dir}
}

// armed puts an armed copy of the test program in the work folder and returns its path.
func (r *run) armed(name string) string {
	bin, td := env(r.t, "REACH_BIN"), env(r.t, "REACH_TD")
	p := filepath.Join(r.dir, name)
	if out, err := exec.Command(bin, "arm", filepath.Join(td, name), "-o", p).CombinedOutput(); err != nil {
		r.t.Fatalf("arm %s: %v\n%s", name, err, out)
	}
	return p
}

// record runs cmd under the recorder. flags come before "--".
func (r *run) record(flags []string, cmd ...string) *run {
	out := filepath.Join(r.dir, "out")
	args := append([]string{"record", "-o", out}, flags...)
	args = append(append(args, "--"), cmd...)
	c := exec.Command(env(r.t, "REACH_BIN"), args...)
	c.Env = append(os.Environ(), "REACH_SET=yes", "CHILD_VAR=c")
	done := time.AfterFunc(4*time.Minute, func() { c.Process.Kill() })
	defer done.Stop()
	b, err := c.CombinedOutput()
	r.out = string(b)
	if err != nil {
		r.t.Fatalf("record %v: %v\n%s", cmd, err, r.out)
	}
	if r.recs, err = record.ReadDir(out); err != nil {
		r.t.Fatalf("%v\n%s", err, r.out)
	}
	for _, rec := range r.recs {
		if len(rec.Warnings) > 0 {
			r.t.Logf("record %d %q warnings: %q", rec.Seq, rec.Name, rec.Warnings)
		}
	}
	return r
}

func (r *run) noWarnings() {
	for _, rec := range r.recs {
		if len(rec.Warnings) > 0 {
			r.t.Errorf("record %q has warnings: %q", rec.Name, rec.Warnings)
		}
	}
}

func (r *run) named(name string) *record.Record {
	for _, rec := range r.recs {
		if rec.Name == name {
			return rec
		}
	}
	r.t.Fatalf("no record %q\n%s", name, r.out)
	return nil
}

func procs(rec *record.Record, exe string) (out []record.Proc) {
	for _, p := range rec.Procs {
		if filepath.Base(p.Exe) == exe {
			out = append(out, p)
		}
	}
	return out
}

func (r *run) one(rec *record.Record, exe string) record.Proc {
	ps := procs(rec, exe)
	if len(ps) != 1 {
		r.t.Fatalf("record %q: %d processes of %s, want 1: %+v\n%s", rec.Name, len(ps), exe, rec.Procs, r.out)
	}
	return ps[0]
}

func want(t *testing.T, what string, got []string, names ...string) {
	t.Helper()
	for _, n := range names {
		if !slices.Contains(got, n) {
			t.Errorf("%s: %s is missing", what, n)
		}
	}
}

func wantNot(t *testing.T, what string, got []string, names ...string) {
	t.Helper()
	for _, n := range names {
		if slices.Contains(got, n) {
			t.Errorf("%s: %s must not be there", what, n)
		}
	}
}

func opened(p record.Proc, op record.Op, path string) bool {
	return slices.ContainsFunc(p.Files, func(f record.File) bool { return f.Op == op && f.Real == path })
}
