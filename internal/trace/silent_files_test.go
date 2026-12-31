//go:build linux

package trace_test

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"testreach/internal/record"
)

func TestSilentReopenThroughProc(t *testing.T) {
	for _, way := range []string{"reopen", "root", "cwd"} {
		t.Run(way, func(t *testing.T) {
			r := watchGap(t)
			p := r.input()
			r.use(way, p).used("n").wantFile(t, p)
		})
	}
}

func TestSilentOpenInRoot(t *testing.T) {
	r := watchGap(t)
	p := r.input()
	r.use("inroot", filepath.Dir(p)).used("n").wantFile(t, p)
}

func TestSilentFailedCreate(t *testing.T) {
	for _, way := range []string{"exclusive", "lockfile"} {
		t.Run(way, func(t *testing.T) {
			r := watchGap(t)
			p := r.input()
			r.use(way, p).used("n").wantFile(t, p)
		})
	}
	t.Run("mv -n", func(t *testing.T) {
		r := watchGap(t)
		p := r.input()
		r.record([]string{"-name", "n"}, "/bin/sh", "-c", "echo mine > "+p+".tmp; mv -n "+p+".tmp "+p+"; echo result $(cat "+p+")")
		r.got(content)
		r.used("n").wantFile(t, p)
	})
}

func TestSilentWrittenByOutsider(t *testing.T) {
	r := watchGap(t)
	p := r.dir + "/shared"
	go func() {
		wait(p + ".made")
		os.WriteFile(p, []byte(content), 0o644)
		os.WriteFile(p+".ready", nil, 0o644)
	}()
	r.use("rewritten", p).used("n").wantFile(t, p)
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
			r := watchGap(t)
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

func TestSilentPassedDescriptor(t *testing.T) {
	r := watchGap(t)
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
	r.use("passed", sock).used("n").wantFile(t, p)
}

func TestSilentHeldLink(t *testing.T) {
	r := watchGap(t)
	p := r.input()
	link := r.dir + "/link"
	os.Symlink("in/conf", link)
	u := r.use("heldlink", link).used("two")
	u.wantFile(t, p)
	for _, f := range u.files {
		if f.Path == link || len(f.Links) > 0 && f.Links[0].Path == link {
			return
		}
	}
	silent(t, "the file was opened through %s, and after the mark nothing says so: %+v", link, u.files)
}

func TestSilentSharedMemoryFile(t *testing.T) {
	p := fmt.Sprintf("/dev/shm/reach-test-%d", os.Getpid())
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Skip(err)
	}
	defer os.Remove(p)
	watchGap(t).use("read", p).used("n").wantFile(t, p)
}

// TestSilentProgramInRenamedFolder: a program that was written during the run must give a warning.
func TestSilentProgramInRenamedFolder(t *testing.T) {
	r := watchGap(t)
	d := r.dir
	r.record([]string{"-name", "n"}, "/bin/sh", "-c", "mkdir "+d+"/a && cp /bin/true "+d+"/a/prog && mv "+d+"/a "+d+"/b && "+d+"/b/prog && echo result ok")
	r.got("ok")
	if w := strings.Join(r.named("n").Warnings, "\n"); !strings.Contains(w, "written during the run") {
		silent(t, "no warning about the new program: %q", w)
	}
}

// TestSilentReplacedWhileHeld: the old file is still an input, although the run made the new one.
func TestSilentReplacedWhileHeld(t *testing.T) {
	r := watchGap(t)
	p := r.input()
	u := r.use("replaced", p).used("three")
	for _, f := range u.files {
		if f.Op == record.Open && f.Real == p && !f.Made {
			return
		}
	}
	if len(u.warnings) == 0 {
		silent(t, "the program read the file that was at %s before the run, and the record calls it made: %+v", p, u.files)
	}
}

// TestSilentDaemonProgram: after a mark, a program that is not looked inside must still be in the
// record as a file, or a new version of it changes nothing. A fork has no record of its start.
func TestSilentDaemonProgram(t *testing.T) {
	r := watchGap(t)
	prog, bin := r.dir+"/daemon", env(t, "REACH_BIN")
	in := func(s string) string { return strings.ReplaceAll(s, "DIR", r.dir) }
	if out, err := exec.Command("cp", "-L", "/bin/sh", prog).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	r.record(nil, "/bin/sh", "-c", in(bin+` mark -setup boot
DIR/daemon -c '( while [ ! -e DIR/go ]; do sleep 0.02; done; echo result `+content+`; : > DIR/done ) &'
`+bin+` mark one
: > DIR/go; while [ ! -e DIR/done ]; do sleep 0.02; done
`+bin+" mark two"))
	r.got(content)
	if len(procs(r.named("two"), "daemon")) != 1 {
		t.Fatalf("the daemon is not in the record: %+v", r.named("two").Procs)
	}
	u := r.used("two")
	for _, f := range u.files {
		if (f.Op == record.Exec || f.Op == record.Open) && f.Real == prog && f.SHA256 != "" {
			return
		}
	}
	if len(u.warnings) == 0 {
		silent(t, "the program %s ran, and it is not among the files that count for this test", prog)
	}
}

// TestSilentWatch: a program is told that somebody outside made a file. The name is an input.
func TestSilentWatch(t *testing.T) {
	for _, way := range []string{"told", "toldlater"} {
		t.Run(way, func(t *testing.T) {
			r := watchGap(t)
			dir := filepath.Dir(r.input())
			go func() {
				wait(dir + ".watched")
				os.WriteFile(dir+"/"+content, nil, 0o644)
			}()
			r.use(way, dir)
			name := map[string]string{"told": "n", "toldlater": "two"}[way]
			u := r.used(name)
			for _, f := range u.files {
				if f.Real == dir+"/"+content || f.Real == dir && f.Op == record.List {
					return
				}
			}
			if len(u.warnings) == 0 {
				silent(t, "the program learned the name of a new file in %s: %+v", dir, u.files)
			}
		})
	}
}
