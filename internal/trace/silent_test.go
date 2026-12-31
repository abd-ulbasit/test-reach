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
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"testreach/internal/record"
)

// These tests ask one question about many ways to use an input: does the record hold it, or at
// least a warning? An input with neither is the one mistake that makes reach skip a test that
// should run.

const content = "the-content"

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
func (r *run) silent(way, arg string) *run {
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
		t.Errorf("SILENT: the content of %s was used, the record does not say so, and there is no warning.\nIt has: %s", path, strings.Join(near, "\n        "))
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
		t.Errorf("SILENT: a server that nobody recorded was used at %s, and there is no warning. Connections: %+v", addr, u.conns)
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
	r := newRun(t).silent("keepalive", s.URL)
	r.got(content + content)
	if opened.Load() != 1 {
		t.Fatalf("%d connections, the test needs one", opened.Load())
	}
	r.used("one").wantConn(t, s.Listener.Addr().String())
	r.used("two").wantConn(t, s.Listener.Addr().String())
}

func TestSilentReopenThroughProc(t *testing.T) {
	for _, way := range []string{"reopen", "root", "cwd"} {
		t.Run(way, func(t *testing.T) {
			r := newRun(t)
			p := r.input()
			r.silent(way, p).used("n").wantFile(t, p)
		})
	}
}

func TestSilentOpenInRoot(t *testing.T) {
	r := newRun(t)
	p := r.input()
	r.silent("inroot", filepath.Dir(p)).used("n").wantFile(t, p)
}

func TestSilentPortGivenBack(t *testing.T) {
	r := newRun(t)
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
	r.silent("freeport", p)
	<-done
	r.used("n").wantConn(t, addr)
}

func TestSilentFailedCreate(t *testing.T) {
	for _, way := range []string{"exclusive", "lockfile"} {
		t.Run(way, func(t *testing.T) {
			r := newRun(t)
			p := r.input()
			r.silent(way, p).used("n").wantFile(t, p)
		})
	}
	t.Run("mv -n", func(t *testing.T) {
		r := newRun(t)
		p := r.input()
		r.record([]string{"-name", "n"}, "/bin/sh", "-c", "echo mine > "+p+".tmp; mv -n "+p+".tmp "+p+"; echo result $(cat "+p+")")
		r.got(content)
		r.used("n").wantFile(t, p)
	})
}

func TestSilentWrittenByOutsider(t *testing.T) {
	r := newRun(t)
	p := r.dir + "/shared"
	go func() {
		wait(p + ".made")
		os.WriteFile(p, []byte(content), 0o644)
		os.WriteFile(p+".ready", nil, 0o644)
	}()
	r.silent("rewritten", p).used("n").wantFile(t, p)
}

// TestSilentDaemon: a server that got its settings from its parent, which has ended. A later test
// uses the server. In the first case the server is a fork, as sshd, nginx and gpg-agent are when
// they go to the background. In the second a start script gives a setting as an argument.
func TestSilentDaemon(t *testing.T) {
	for name, start := range map[string]string{
		"fork":         "read x < DIR/in/conf; set -- $x; ( . DIR/serve.sh ) &",
		"start script": "read x < DIR/in/conf; /bin/sh DIR/serve.sh $x &",
	} {
		t.Run(name, func(t *testing.T) {
			r := newRun(t)
			p, bin := r.input(), env(t, "REACH_BIN")
			in := func(s string) string { return strings.ReplaceAll(s, "DIR", r.dir) }
			os.WriteFile(r.dir+"/serve.sh", []byte(in("while [ ! -e DIR/go ]; do sleep 0.02; done; echo result $1; : > DIR/done\n")), 0o644)
			r.record(nil, "/bin/sh", "-c", bin+` mark -setup boot
/bin/sh -c '`+in(start)+`'
`+bin+` mark one
`+in(": > DIR/go; while [ ! -e DIR/done ]; do sleep 0.02; done")+`
`+bin+` mark two`)
			r.got(content)
			if !strings.Contains(fmt.Sprintf("%+v", r.named("two").Procs), "/done") {
				t.Fatalf("the daemon is not in the record: %+v", r.named("two").Procs)
			}
			r.used("one").wantFile(t, p)
			r.used("two").wantFile(t, p)
		})
	}
}

func TestSilentTypeList(t *testing.T) {
	r := newRun(t)
	r.record([]string{"-name", "n"}, r.armed("typelist"))
	r.got("Field")
	u := r.used("n")
	if len(u.types) == 0 && len(u.warnings) == 0 {
		t.Errorf("SILENT: a type was found by its name, and there is neither the name nor a warning")
	}
}

func TestSilentSecondDoor(t *testing.T) {
	r := newRun(t)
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
	t.Errorf("SILENT: main.twoDoors ran and is not in the record. Warnings: %q", rec.Warnings)
}

func TestSilentUndumpable(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root may look at every process")
	}
	l := outside(t, "127.0.0.1:0")
	defer l.Close()
	newRun(t).silent("hidden", l.Addr().String()).used("n").wantConn(t, l.Addr().String())
}

func TestSilentPassedDescriptor(t *testing.T) {
	r := newRun(t)
	p, sock := r.input(), r.dir+"/s"
	go func() {
		for range 3000 {
			c, err := net.Dial("unix", sock)
			if err != nil {
				time.Sleep(10 * time.Millisecond)
				continue
			}
			f, err := os.Open(p)
			if err != nil {
				t.Error(err)
				return
			}
			c.(*net.UnixConn).WriteMsgUnix([]byte("x"), syscall.UnixRights(int(f.Fd())), nil)
			f.Close()
			c.Close()
			return
		}
	}()
	r.silent("passed", sock).used("n").wantFile(t, p)
}

func TestSilentClient(t *testing.T) {
	r := newRun(t)
	p := r.dir + "/addr"
	go func() {
		if c, err := net.Dial("tcp", wait(p)); err == nil {
			io.WriteString(c, content)
			c.Close()
		}
	}()
	u := r.silent("asked", p).used("n")
	if len(u.conns) == 0 && len(u.warnings) == 0 {
		t.Errorf("SILENT: a client that nobody recorded told the server what to do")
	}
}

func TestSilentHeldLink(t *testing.T) {
	r := newRun(t)
	p := r.input()
	link := r.dir + "/link"
	os.Symlink("in/conf", link)
	u := r.silent("heldlink", link).used("two")
	u.wantFile(t, p)
	for _, f := range u.files {
		if f.Path == link || len(f.Links) > 0 && f.Links[0].Path == link {
			return
		}
	}
	t.Errorf("SILENT: the file was opened through %s, and after the mark nothing says so: %+v", link, u.files)
}

func TestSilentSharedMemoryFile(t *testing.T) {
	p := fmt.Sprintf("/dev/shm/reach-test-%d", os.Getpid())
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Skip(err)
	}
	defer os.Remove(p)
	newRun(t).silent("read", p).used("n").wantFile(t, p)
}

// TestSilentCallsOutsideTheTable: the design says that a system call which the recorder does not
// understand is logged.
func TestSilentCallsOutsideTheTable(t *testing.T) {
	t.Run("chmod", func(t *testing.T) {
		r := newRun(t)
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
			t.Errorf("SILENT: the program learned that %s is there", p)
		}
	})
	t.Run("msgget", func(t *testing.T) {
		r := newRun(t)
		r.record([]string{"-name", "n"}, r.armed("silent"), "queue", "")
		r.got("true")
		exec.Command("ipcrm", "-Q", "0x7265").Run()
		if len(r.used("n").warnings) == 0 {
			t.Errorf("SILENT: a message queue was opened")
		}
	})
}

// TestSilentPipeFromOutside: what the caller of reach hands to the command.
func TestSilentPipeFromOutside(t *testing.T) {
	r := newRun(t)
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
		t.Errorf("SILENT: input came through a pipe from outside")
	}
}

// TestSilentProgramInRenamedFolder: a program that was written during the run must give a warning.
func TestSilentProgramInRenamedFolder(t *testing.T) {
	r := newRun(t)
	d := r.dir
	r.record([]string{"-name", "n"}, "/bin/sh", "-c", "mkdir "+d+"/a && cp /bin/true "+d+"/a/prog && mv "+d+"/a "+d+"/b && "+d+"/b/prog && echo result ok")
	r.got("ok")
	if w := strings.Join(r.named("n").Warnings, "\n"); !strings.Contains(w, "written during the run") {
		t.Errorf("SILENT: no warning about the new program: %q", w)
	}
}

// TestEscape: a child that asks not to be traced can not read anything.
func TestEscape(t *testing.T) {
	r := newRun(t)
	p := r.input()
	r.record([]string{"-name", "n"}, filepath.Join(env(t, "REACH_TD"), "silent"), "escape", p)
	r.got(fmt.Sprintf("child ended with %d", int(syscall.ENOSYS)))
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
	r := newRun(t)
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
	t.Errorf("SILENT: C code asked for CHILD_VAR: %+v", r.used("one").env)
}

func TestSilentLinesWithProfile(t *testing.T) {
	r := newRun(t)
	plain, prof, fast := r.dir+"/plain", r.dir+"/prof", r.dir+"/fast"
	buildWith(t, "0", plain, "pgo")
	if b, err := exec.Command(plain, prof).CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, b)
	}
	buildWith(t, "0", fast, "pgo", "-pgo="+prof)
	lines := func(prog string) (out []string) {
		r := newRun(t)
		r.recordBuilt(prog)
		for _, p := range r.recs[0].Procs {
			out = append(out, p.Lines...)
		}
		t.Logf("%s: lines %q warnings %q", filepath.Base(prog), out, r.recs[0].Warnings)
		if len(r.recs[0].Warnings) > 0 {
			out = append(out, "main.whereAmI")
		}
		return out
	}
	want(t, "without a profile", lines(plain), "main.whereAmI")
	want(t, "SILENT: with a profile", lines(fast), "main.whereAmI")
}
