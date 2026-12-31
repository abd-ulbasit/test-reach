//go:build linux

// One test for one thing that a program does, and the entry or warning that it must leave.
package trace_test

import (
	"bytes"
	"debug/elf"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"testing"

	"testreach/internal/record"
)

// does records the test program doing one thing.
func does(t *testing.T, way, arg string) *run {
	t.Helper()
	r := newRun(t)
	return r.record([]string{"-name", "n"}, r.armed("entries"), way, strings.ReplaceAll(arg, "DIR", r.dir))
}

// put makes a file that was there before the recording.
func put(t *testing.T, p, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o755); err != nil {
		t.Fatal(err)
	}
}

// prepared is does for a program that needs a file which was there before.
func prepared(t *testing.T, way string, files ...string) (*run, string) {
	t.Helper()
	r := newRun(t)
	p := r.dir + "/conf"
	for _, suffix := range files {
		put(t, p+suffix, content)
	}
	return r.record([]string{"-name", "n"}, r.armed("entries"), way, p), p
}

func entries(rec *record.Record, real string) (out []record.File) {
	for _, p := range rec.Procs {
		for _, f := range p.Files {
			if f.Real == real {
				out = append(out, f)
			}
		}
	}
	return out
}

func has(t *testing.T, rec *record.Record, real string, is func(record.File) bool) {
	t.Helper()
	if got := entries(rec, real); !slices.ContainsFunc(got, is) {
		t.Errorf("record %q: no such entry for %s: %+v", rec.Name, real, got)
	}
}

func stat(f record.File) bool { return f.Op == record.Stat }

func input(f record.File) bool { return f.Op == record.Open && f.SHA256 != "" && !f.Made }

func warned(t *testing.T, rec *record.Record, part string) {
	t.Helper()
	if !strings.Contains(strings.Join(rec.Warnings, "\n"), part) {
		t.Errorf("record %q: no warning with %q: %q", rec.Name, part, rec.Warnings)
	}
}

func TestAPathHandleIsALookAtTheFile(t *testing.T) {
	r, p := prepared(t, "opath", "")
	has(t, r.named("n"), p, stat)
}

func TestCreatingIsALookThatFindsNothing(t *testing.T) {
	r := does(t, "create", "DIR/new")
	has(t, r.named("n"), r.dir+"/new", func(f record.File) bool { return stat(f) && f.Missing })
}

func TestWritingIntoAFileIsALookAtIt(t *testing.T) {
	r, p := prepared(t, "writeold", "")
	has(t, r.named("n"), p, stat)
}

func TestReadingTheEnvironmentThroughProc(t *testing.T) {
	r := does(t, "environ", "")
	p := r.one(r.named("n"), "entries")
	if !slices.ContainsFunc(p.Env, func(e record.EnvRead) bool { return e.Name == "*" }) {
		t.Errorf("environment: %+v", p.Env)
	}
}

func TestANameThatCanNotBeReadIsAWarning(t *testing.T) {
	warned(t, does(t, "badname", "").named("n"), "openat")
}

// A mkdir that is refused tells that the name is there, and makes nothing.
func TestARefusedCreateMakesNothing(t *testing.T) {
	r, p := prepared(t, "mkdirover", "")
	has(t, r.named("n"), p, stat)
	has(t, r.named("n"), p, input)
}

func TestARefusedExclusiveOpenIsALookAtTheFile(t *testing.T) {
	r, p := prepared(t, "exclusive", "")
	has(t, r.named("n"), p, stat)
}

// A trap that was taken out before a fork is missing in the copy too, and is written again.
func TestAForkedChildIsWatchedLikeItsParent(t *testing.T) {
	r := does(t, "forkrun", "")
	for _, p := range procs(r.named("one"), "entries") {
		if p.Parent != 0 {
			want(t, "entered in the child", p.Hit, "main.work")
			return
		}
	}
	t.Errorf("no child: %+v", r.named("one").Procs)
}

func TestExchangedNamesAreAWarning(t *testing.T) {
	r, _ := prepared(t, "exchange", "", ".other")
	warned(t, r.named("n"), "exchanged")
}

// A file that has lost its name is still held, and can be read. Whether it counts as made by
// the run stays with the file.
func TestAHeldFileThatLostItsName(t *testing.T) {
	for way, made := range map[string]bool{"goneold": false, "gonemade": true, "overmade": true} {
		t.Run(way, func(t *testing.T) {
			r, p := prepared(t, way, "")
			r.noWarnings()
			var held []record.File
			for _, f := range entries(r.named("two"), p) {
				if f.Op == record.Open {
					held = append(held, f)
				}
			}
			if len(held) == 0 {
				t.Fatalf("the held file is not there: %+v", r.named("two").Procs)
			}
			for _, f := range held {
				if f.Made != made || !made && f.SHA256 == "" {
					t.Errorf("made %v, want %v: %+v", f.Made, made, f)
				}
			}
		})
	}
}

func TestAnOldFileRenamedOverAMadeOneIsAnInput(t *testing.T) {
	r, p := prepared(t, "oldover", ".old")
	has(t, r.named("n"), p, input)
}

func TestARemovedNameIsNoLongerMade(t *testing.T) {
	r := newRun(t)
	p := r.dir + "/conf"
	go func() {
		wait(p + ".removed")
		os.WriteFile(p, []byte(content), 0o644)
		os.WriteFile(p+".ready", nil, 0o644)
	}()
	r.record([]string{"-name", "n"}, r.armed("entries"), "remade", p)
	r.got(content)
	has(t, r.named("n"), p, input)
}

func TestAFileOpenForReadingAndWritingIsHeld(t *testing.T) {
	r, p := prepared(t, "readwrite", "")
	has(t, r.named("two"), p, input)
}

// A watch counts as a listing of the folder, in a fork and in a new program too.
func TestAChildHasTheWatchesOfItsParent(t *testing.T) {
	for way, mark := range map[string]string{"watchfork": "two", "watchexec": "one"} {
		t.Run(way, func(t *testing.T) {
			r := does(t, way, "DIR")
			for _, p := range procs(r.named(mark), "entries") {
				if p.Parent != 0 && opened(p, record.List, r.dir) {
					return
				}
			}
			t.Errorf("no child that lists %s: %+v", r.dir, r.named(mark).Procs)
		})
	}
}

// kcmp is the call that tells whether two processes share their memory. Not every kernel has it.
func kcmp() bool {
	nr := map[string]uintptr{"arm64": 272, "amd64": 312}[runtime.GOARCH]
	_, _, e := syscall.Syscall(nr, uintptr(os.Getpid()), uintptr(os.Getpid()), 1)
	return e != syscall.ENOSYS
}

// It takes ten seconds: a mark waits for a child, and then for the thread.
func TestAThreadThatDoesNotStopForAMarkIsAWarning(t *testing.T) {
	if !kcmp() {
		t.Skip("KNOWN FAULT: without kcmp the child hangs, see TestACopyOfTheMemoryIsNotTakenForTheMemory")
	}
	r := newRun(t)
	up := r.dir + "/up"
	r.record(nil, "/bin/sh", "-c", r.armed("entries")+" stuck "+up+" & while [ ! -e "+up+" ]; do sleep 0.02; done; "+
		env(t, "REACH_BIN")+" mark one; wait")
	warned(t, r.named("one"), "did not stop")
}

func TestAProgramThatDiesOfATrapIsAWarning(t *testing.T) {
	r := newRun(t)
	r.record([]string{"-name", "n"}, "/bin/sh", "-c", r.armed("entries")+" dies x; true")
	warned(t, r.named("n"), "died of SIGTRAP")
}

func TestCallsThatAreNotFollowedAreWarnings(t *testing.T) {
	warned(t, does(t, "ring", "").named("n"), "io_uring_setup")
	warned(t, does(t, "statmount", "").named("n"), "system call 457")
}

func TestAChildThatAsksNotToBeTracedIsAWarning(t *testing.T) {
	warned(t, does(t, "untraced", "").named("n"), "CLONE_UNTRACED")
}

func TestANewProgramKeepsTheWarnings(t *testing.T) {
	warned(t, does(t, "afterexec", "").named("one"), "io_uring_setup")
}

// connection is the one entry for an address.
func connection(t *testing.T, r *run, addr string) record.Conn {
	t.Helper()
	for _, c := range r.one(r.named("n"), "entries").Conns {
		if c.Addr == addr {
			return c
		}
	}
	t.Fatalf("no connection to %s: %+v", addr, r.named("n").Procs)
	return record.Conn{}
}

func result(r *run) string {
	return strings.TrimSpace(r.out[strings.LastIndex(r.out, "result ")+len("result "):])
}

func TestASendByUDPIsNeverHeard(t *testing.T) {
	r := does(t, "udp", "")
	if c := connection(t, r, result(r)); c.Recorded {
		t.Errorf("%+v", c)
	}
}

func TestAnotherMachineIsNeverOneOfTheRun(t *testing.T) {
	r := does(t, "faraway", "")
	if c := connection(t, r, result(r)); c.Recorded || c.Nobody {
		t.Errorf("%+v", c)
	}
}

// Only a refused connection says that nobody is there.
func TestWhenNobodyIsThere(t *testing.T) {
	r := does(t, "unanswered", "")
	if c := connection(t, r, "127.0.0.1:9"); !c.Nobody || c.Recorded {
		t.Errorf("refused: %+v", c)
	}
	if c := connection(t, r, "127.255.255.255:9"); c.Nobody || c.Recorded {
		t.Errorf("failed for another reason: %+v", c)
	}
}

func TestASocketFileThatIsNotThereIsAMissingFile(t *testing.T) {
	r := does(t, "nosocket", "DIR/none")
	has(t, r.named("n"), r.dir+"/none", func(f record.File) bool { return f.Missing })
}

func TestSocketNamesFromTheCurrentFolder(t *testing.T) {
	r := does(t, "relsocket", "DIR")
	r.noWarnings()
	if c := connection(t, r, r.dir+"/s"); !c.Recorded {
		t.Errorf("%+v", c)
	}
}

func TestEveryCallWithANameLeavesAnEntry(t *testing.T) {
	r := newRun(t)
	names := []string{"faccessat", "faccessat2", "statx", "openat2", "linkat", "truncate", "statfs", "getxattr",
		"setxattr", "lsetxattr", "listxattr", "removexattr", "mknodat", "fchmodat", "fchmodat2", "fchownat",
		"utimensat", "renameat2", "inotify", "execveat"}
	for _, n := range names {
		if n != "mknodat" {
			put(t, r.dir+"/"+n, "#!/bin/sh\nexit 0\n")
		}
	}
	os.Mkdir(r.dir+"/chdir", 0o755)
	r.record([]string{"-name", "n"}, r.armed("entries"), "calls", r.dir)
	r.got("called")
	r.noWarnings()
	for _, n := range append(names, "chdir") {
		if len(entries(r.named("n"), r.dir+"/"+n)) == 0 {
			t.Errorf("%s left no entry", n)
		}
	}
	var sent []string
	for _, c := range r.one(r.named("n"), "entries").Conns {
		sent = append(sent, c.Addr)
	}
	want(t, "sent to", sent, "127.0.0.1:7001", "127.0.0.1:7002")
}

func TestTheDynamicLoaderIsAnInput(t *testing.T) {
	f, err := elf.Open("/bin/true")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var loader string
	for _, p := range f.Progs {
		if p.Type == elf.PT_INTERP {
			b, _ := io.ReadAll(p.Open())
			loader = strings.TrimRight(string(b), "\x00")
		}
	}
	if loader == "" {
		t.Fatal("/bin/true has no loader")
	}
	r := newRun(t)
	r.record([]string{"-name", "n"}, "/bin/true")
	p := r.one(r.named("n"), "true")
	if !slices.ContainsFunc(p.Files, func(f record.File) bool { return f.Op == record.Exec && f.Path == loader }) {
		t.Errorf("no exec of %s: %+v", loader, p.Files)
	}
}

func TestAScriptThatIsStartedIsAnInput(t *testing.T) {
	r := newRun(t)
	p := r.dir + "/script"
	put(t, p, "#!/bin/sh\necho result ran\n")
	r.record([]string{"-name", "n"}, p)
	r.got("ran")
	has(t, r.named("n"), p, func(f record.File) bool { return f.Op == record.Exec && f.SHA256 != "" })
}

func TestAFileThatTheCallerHandsOverIsAnInput(t *testing.T) {
	r := newRun(t)
	p, out := r.input(), r.dir+"/out"
	f, err := os.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	c := exec.Command(env(t, "REACH_BIN"), "record", "-o", out, "-name", "n", "--", "/bin/sh", "-c", "read x; echo result $x")
	c.Stdin = f
	if b, err := c.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, b)
	}
	if r.recs, err = record.ReadDir(out); err != nil {
		t.Fatal(err)
	}
	has(t, r.named("n"), p, input)
}

func TestARecorderThatIsToldToStopDoesNotSayItFinished(t *testing.T) {
	r := newRun(t)
	out := r.dir + "/out"
	c := exec.Command(env(t, "REACH_BIN"), "record", "-o", out, "--", "/bin/sh", "-c", ": > "+r.dir+"/up; sleep 30")
	var said bytes.Buffer
	c.Stderr = &said
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	wait(r.dir + "/up")
	c.Process.Signal(syscall.SIGTERM)
	if err := c.Wait(); err == nil {
		t.Errorf("the recorder ended well: %s", said.String())
	}
	if _, err := record.ReadDir(out); err == nil || !strings.Contains(err.Error(), "incomplete") {
		t.Errorf("reader: %v", err)
	}
}

func TestTheRecordSaysWhatWasIgnored(t *testing.T) {
	r := newRun(t)
	r.record([]string{"-ignore", r.dir + "/out-of-sight", "-name", "n"}, "/bin/true")
	if got := r.named("n").Ignored; !slices.Equal(got, []string{r.dir + "/out-of-sight"}) {
		t.Errorf("ignored: %q", got)
	}
}

func TestLookingATypeUpByNameIsNotReadingTheList(t *testing.T) {
	r := newRun(t)
	r.record([]string{"-name", "n"}, r.armed("types"))
	wantNot(t, "types", r.one(r.named("n"), "types").Types, "*")
}

// A function that starts with an instruction the recorder can not run for it is not asked for
// its arguments. The index is changed to have such a function.
func TestAnUnknownFirstInstructionOfAProbeIsAWarning(t *testing.T) {
	r := newRun(t)
	p := r.armed("straight")
	raw, err := os.ReadFile(p + ".reach")
	if err != nil {
		t.Fatal(err)
	}
	var ix map[string]any
	if err := json.Unmarshal(raw, &ix); err != nil {
		t.Fatal(err)
	}
	for _, f := range ix["Funcs"].([]any) {
		fn := f.(map[string]any)
		if slices.Contains(fn["Names"].([]any), "runtime.funcline1") {
			fn["Orig"] = "AAAAAAAAAAA=" // zeros
		}
	}
	// Numbers above 2^53 would lose digits, and addresses are far below that.
	if raw, err = json.Marshal(ix); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p+".reach", raw, 0o644); err != nil {
		t.Fatal(err)
	}
	r.record([]string{"-name", "n"}, p)
	warned(t, r.named("n"), "unknown instruction")
}
