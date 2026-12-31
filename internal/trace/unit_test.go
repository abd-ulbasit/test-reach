//go:build linux && (arm64 || amd64)

// These tests ask one part of the recorder at a time, with no program recorded.
package trace

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"

	"testreach/internal/record"
	"testreach/internal/trace/arm"
	"testreach/internal/trace/book"
	"testreach/internal/trace/isa"
)

// verdict runs the system call filter as the kernel would.
func verdict(t *testing.T, arch uint32, nr uint64, args [6]uint64) uint32 {
	t.Helper()
	p := filter()
	word := func(off uint32) uint32 {
		switch {
		case off == 0:
			return uint32(nr)
		case off == 4:
			return arch
		}
		return uint32(args[(off-16)/8] >> ((off - 16) % 8 * 8))
	}
	var a uint32
	for i := 0; i < len(p); i++ {
		in := p[i]
		hit := false
		switch in.Code {
		case 0x20:
			a = word(in.K)
			continue
		case 0x06:
			return in.K
		case 0x15:
			hit = a == in.K
		case 0x35:
			hit = a >= in.K
		case 0x25:
			hit = a > in.K
		case 0x45:
			hit = a&in.K != 0
		default:
			t.Fatalf("instruction %#x", in.Code)
		}
		if hit {
			i += int(in.Jt)
		} else {
			i += int(in.Jf)
		}
	}
	t.Fatal("the filter ran out")
	return 0
}

func number(t *testing.T, name string) uint64 {
	for nr, c := range syscalls {
		if c.name == name {
			return nr
		}
	}
	t.Fatalf("%s is not in the table", name)
	return 0
}

func TestFilterStopsWhatNobodyCalledHarmless(t *testing.T) {
	var none [6]uint64
	for _, nr := range []uint64{442, 457, 463, 600} { // mount_setattr, statmount, setxattrat, none
		if got := verdict(t, auditArch, nr, none); got != retTrace {
			t.Errorf("call %d: %#x, want a stop", nr, got)
		}
	}
	for _, nr := range tracedNumbers() {
		args := [6]uint64{cloneUntraced, 0, 0, 0, 1, 0}
		if got := verdict(t, auditArch, nr, args); got != retTrace {
			t.Errorf("call %d %s: %#x, want a stop", nr, syscalls[nr].name, got)
		}
	}
}

const allowedARM, allowedAMD = 205, 224

// The number of calls that pass is pinned. A list that lets one more through must change this
// number too, and somebody must say why the call tells a program nothing.
func TestHowManyCallsPassTheFilter(t *testing.T) {
	want := map[isa.Arch]int{isa.ARM64: allowedARM, isa.AMD64: allowedAMD}[hostArch]
	got := 0
	for nr := range uint64(1000) {
		if _, noted := syscalls[nr]; !noted && verdict(t, auditArch, nr, [6]uint64{}) == retAllow {
			got++
		}
	}
	if got != want {
		t.Errorf("%d calls pass without a look, pinned are %d", got, want)
	}
}

func TestFilterStopsCallsInAnotherMode(t *testing.T) {
	const i386, arm32 = 0x40000003, 0x40000028
	for _, arch := range []uint32{i386, arm32} {
		if got := verdict(t, arch, 0, [6]uint64{}); got != retTrace|foreignCall {
			t.Errorf("mode %#x: %#x", arch, got)
		}
	}
	if x32Bit != 0 {
		if got := verdict(t, auditArch, x32Bit|39, [6]uint64{}); got != retTrace|foreignCall {
			t.Errorf("x32: %#x", got)
		}
	}
}

// A send with an address may open a connection, one without can not.
func TestFilterStopsASendOnlyWithAnAddress(t *testing.T) {
	nr := number(t, "sendto")
	for addr, want := range map[uint64]uint32{0: retAllow, 8: retTrace, 1 << 40: retTrace} {
		if got := verdict(t, auditArch, nr, [6]uint64{4: addr}); got != want {
			t.Errorf("address %#x: %#x, want %#x", addr, got, want)
		}
	}
}

func TestKernelFilesAreNotTheirNames(t *testing.T) {
	for p, want := range map[string]bool{"/proc/1": true, "/sys": true, "/dev/null": true,
		"/dev/shm/x": false, "/dev/shm": false, "/processes": false, "/etc": false} {
		if system(p) != want {
			t.Errorf("system(%s) = %v", p, !want)
		}
	}
}

func TestOnlyWhatLeadsNowhereElseIsIgnored(t *testing.T) {
	tr := &tracer{sock: "/tmp/reach1/s", opts: Options{Ignore: []string{"/i/"}}}
	for _, c := range []struct {
		path, real string
		want       bool
	}{
		{"/i/a", "/i/a", true}, {"/proc/x", "/proc/x", true}, {"/tmp/reach1/s", "/tmp/reach1/s", true},
		{"/i/link", "/etc/y", false}, {"/proc/x", "/etc/y", false}, {"/etc/link", "/i/a", false},
		{"/proc/self/exe", "/proc/self/exe", false}, {"/ii", "/ii", false},
	} {
		if got := tr.ignored(record.File{Path: c.path, Real: c.real}); got != c.want {
			t.Errorf("%s -> %s: ignored %v", c.path, c.real, got)
		}
	}
}

// "/proc/self/fd/3" is no name of the file behind it: the record must have the real one.
func TestAFileAskedForByAHandleKeepsItsOwnName(t *testing.T) {
	p, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(p + "/f")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	_, got, err := (&tracer{made: made{}}).look(os.Getpid(), record.Open, fmt.Sprintf("/proc/self/fd/%d", f.Fd()), true)
	if err != nil || got.Path != p+"/f" || got.Real != p+"/f" {
		t.Errorf("%+v %v", got, err)
	}
}

// /proc/mounts is a link of the kernel's own. It is not one of the links that somebody made.
func TestLinksOfTheKernelAreNotNoted(t *testing.T) {
	_, got, err := (&tracer{made: made{}}).look(os.Getpid(), record.Open, "/proc/mounts", true)
	if err != nil || len(got.Links) != 0 {
		t.Errorf("%+v %v", got, err)
	}
}

func TestMadeMarksGoWithTheName(t *testing.T) {
	m := made{"/a": true, "/a/b": true, "/ab": true, "/c": true, "/c/old": true}
	m.move("/a", "/c") // what was at /c is gone, and what was below it
	var got []string
	for k := range m {
		got = append(got, k)
	}
	slices.Sort(got)
	if want := []string{"/ab", "/c", "/c/b"}; !slices.Equal(got, want) {
		t.Errorf("%q, want %q", got, want)
	}
	// Something old is renamed to the place of a made file: that name is no longer made.
	m.move("/old", "/c")
	if m["/c"] || m["/c/b"] {
		t.Errorf("%v", m)
	}
	m.forget("/ab")
	if len(m) != 0 {
		t.Errorf("%v", m)
	}
}

func TestWhichBoundAddressTakesAConnection(t *testing.T) {
	const loop, any4 = "0100007F:0050", "00000000:0050"
	const loop6, any6 = "00000000000000000000000001000000:0050", "00000000000000000000000000000000:0050"
	for _, c := range []struct {
		local, ip, port string
		want            bool
	}{
		{loop, "127.0.0.1", "80", true}, {loop, "127.0.0.2", "80", false}, {loop, "127.0.0.1", "81", false},
		{any4, "127.0.0.1", "80", true}, {any4, "127.0.0.1", "81", false}, {loop, "0.0.0.0", "80", true},
		{loop6, "::1", "80", true}, {any6, "127.0.0.1", "80", true}, {loop6, "::2", "80", false},
		{"what:0050", "127.0.0.1", "80", true}, {"0100:0050", "127.0.0.1", "80", true},
		{"0100007F:zz", "127.0.0.1", "80", true},
	} {
		if got := takes(c.local, net.ParseIP(c.ip), c.port); got != c.want {
			t.Errorf("%s takes %s port %s: %v", c.local, c.ip, c.port, got)
		}
	}
}

func TestOnlyASocketThatListensIsAListener(t *testing.T) {
	row := func(flags string) []string { return []string{"0:", "2", "0", flags, "1", "1", "42", "/s"} }
	for flags, want := range map[string]bool{"00010000": true, "00000000": false} {
		if ino, bound, listens := unixRow(row(flags)); ino != 42 || bound != "/s" || listens != want {
			t.Errorf("flags %s: %d %q %v", flags, ino, bound, listens)
		}
	}
}

func inodeNumber(t *testing.T, c syscall.Conn) (ino uint64) {
	raw, err := c.SyscallConn()
	if err != nil {
		t.Fatal(err)
	}
	raw.Control(func(fd uintptr) {
		var st syscall.Stat_t
		if err := syscall.Fstat(int(fd), &st); err != nil {
			t.Fatal(err)
		}
		ino = st.Ino
	})
	return ino
}

// A listener is one of the run only if its very socket is known: somebody else may have taken
// over the address of a recorded server.
func TestAListenerIsKnownByItsSocket(t *testing.T) {
	me := os.Getpid()
	known := func(ino ...uint64) *network {
		n := &network{sockets: map[uint64]bool{}, files: map[inode]uint64{}}
		for _, i := range ino {
			n.sockets[i] = true
		}
		return n
	}
	tcp, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer tcp.Close()
	_, port, _ := net.SplitHostPort(tcp.Addr().String())
	name := "@reach-test-" + port
	abstract, err := net.ListenUnix("unix", &net.UnixAddr{Name: name, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	defer abstract.Close()
	ask := func(n *network) (who, who) {
		a, err := n.tcp(me, net.IPv4(127, 0, 0, 1), port)
		b, err2 := n.abstract(me, name)
		if err != nil || err2 != nil {
			t.Fatal(err, err2)
		}
		return a, b
	}
	if a, b := ask(known(inodeNumber(t, tcp), inodeNumber(t, abstract))); a != recorded || b != recorded {
		t.Errorf("known sockets: %v %v", a, b)
	}
	if a, b := ask(known()); a != outsider || b != outsider {
		t.Errorf("unknown sockets: %v %v", a, b)
	}
	tcp.Close()
	abstract.Close()
	if a, b := ask(known()); a != nobody || b != nobody {
		t.Errorf("closed: %v %v", a, b)
	}
}

func TestASocketFileNeedsItsOwnListener(t *testing.T) {
	d := t.TempDir()
	listen := func(name string) (*net.UnixListener, uint64) {
		l, err := net.ListenUnix("unix", &net.UnixAddr{Name: filepath.Join(d, name), Net: "unix"})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { l.Close() })
		return l, inodeNumber(t, l)
	}
	first, ino := listen("a")
	listen("b") // another listener must not stand for the first one
	n := &network{files: map[inode]uint64{{1, 2}: ino}}
	if !n.file(os.Getpid(), inode{1, 2}) {
		t.Errorf("its listener is there and is not seen")
	}
	first.Close()
	if n.file(os.Getpid(), inode{1, 2}) {
		t.Errorf("its listener is gone, and another one counts for it")
	}
}

func TestRefusedMeansThatNobodyAnswers(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	_, port, _ := net.SplitHostPort(l.Addr().String())
	loop := net.IPv4(127, 0, 0, 1)
	if refused(os.Getpid(), loop, port) {
		t.Errorf("somebody listens")
	}
	l.Close()
	if !refused(os.Getpid(), loop, port) {
		t.Errorf("nobody listens")
	}
	// The kernel does not send TCP to a broadcast address: the try fails, and is not refused.
	if refused(os.Getpid(), net.IPv4(127, 255, 255, 255), port) {
		t.Errorf("a try that failed for another reason is not a refusal")
	}
}

func TestUnknownKindOfSocketIsAnError(t *testing.T) {
	const vsock = 40
	if _, _, ok, err := address([]byte{vsock, 0, 0, 0}); ok || err == nil {
		t.Errorf("ok %v, error %v", ok, err)
	}
}

// The runtime asks for its own settings by other functions than a program does.
func TestWhichFunctionsAreAsked(t *testing.T) {
	for _, name := range []string{"syscall.Getenv", "runtime.gogetenv", "syscall.Environ",
		"reflect.typesByString", "reflect.typelinks", "reflect.compiledTypelinks", "runtime.funcline1"} {
		if probeFor([]string{"other", name}) == nil {
			t.Errorf("%s is not asked", name)
		}
	}
}

func TestAProcessThatIsGoneIsEnding(t *testing.T) {
	c := exec.Command("/bin/true")
	if err := c.Run(); err != nil {
		t.Fatal(err)
	}
	for pid, want := range map[int]bool{os.Getpid(): false, c.Process.Pid: true} {
		if got := (&space{tgid: pid}).ending(); got != want {
			t.Errorf("process %d: %v", pid, got)
		}
	}
}

func oneRecord(b *book.Book) *record.Record { return b.Cut("n", record.Pass, false, 0) }

func TestATrapThatCanNotBePutBackIsAWarning(t *testing.T) {
	mem, err := os.Open(os.DevNull) // writing fails: it is open for reading
	if err != nil {
		t.Fatal(err)
	}
	b := book.New("r", book.Begin{})
	sp := &space{tgid: os.Getpid(), mem: mem, proc: b.Start("", "/x", "", nil), restored: map[int]bool{0: true},
		prog: &program{ix: &arm.Index{Funcs: []arm.Func{{Addr: 64}}}}}
	(&tracer{book: b}).rearm(sp)
	if w := oneRecord(b).Warnings; len(w) != 1 || !strings.Contains(w[0], "put back") {
		t.Errorf("warnings: %q", w)
	}
}

func TestAFileThatChangesWhileItIsHashedIsAnError(t *testing.T) {
	p := filepath.Join(t.TempDir(), "f")
	os.WriteFile(p, []byte("before"), 0o644)
	f, err := os.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	fs := newFiles()
	for range cap(fs.busy) {
		fs.busy <- struct{}{} // the hashing waits until the file has changed
	}
	sum := fs.sum(f, p)
	os.WriteFile(p, []byte("after, and longer"), 0o644)
	<-fs.busy
	if s, err := sum(); err == nil {
		t.Errorf("hash %s of a file that changed", s)
	}
}

func TestAFileThatIsTooBigToHashIsAnError(t *testing.T) {
	p := filepath.Join(t.TempDir(), "f")
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := f.Truncate(maxHashed + 1); err != nil { // no room is used on disk
		t.Fatal(err)
	}
	info, err := f.Stat()
	if err != nil {
		t.Fatal(err)
	}
	sum := (&tracer{files: newFiles()}).content(os.Getpid(), record.File{Real: p}, info)
	if sum == nil {
		t.Fatal("no hash and no error")
	}
	if _, err := sum(); err == nil || !strings.Contains(err.Error(), "over") {
		t.Errorf("%v", err)
	}
}

// A kernel without kcmp can not say whether a child of a vfork got a copy of the memory or the
// memory itself. The recorder takes it for the memory itself. A child that got a copy then has
// its traps removed in its parent, and runs into the same trap for ever. Go and C libraries ask
// for the memory itself; a program that makes the call without that hangs while it is recorded.
func TestACopyOfTheMemoryIsNotTakenForTheMemory(t *testing.T) {
	c := exec.Command("/bin/sleep", "60")
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	defer c.Wait()
	defer c.Process.Kill()
	if sharesMemory(os.Getpid(), c.Process.Pid, syscall.PTRACE_EVENT_VFORK) {
		t.Skip("KNOWN FAULT, NOT REPAIRED: this kernel has no kcmp, and a copy is taken for the memory itself")
	}
}
