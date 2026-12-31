// silent uses inputs in ways that a recorder may not see. The first argument picks one way.
// Each prints what it got, so that a test knows that the input was really used.
package main

import (
	"fmt"
	"io"
	"iter"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"syscall"
	"time"
	"unsafe"

	"td/mk"
)

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func read(p string) string {
	b, err := os.ReadFile(p)
	must(err)
	return string(b)
}

// await waits for a file that somebody outside makes.
func await(p string) {
	for {
		if _, err := os.Stat(p); err == nil {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// keepalive asks a server once before a mark and once after it, over the same connection.
func keepalive(url string) string {
	get := func() string {
		r, err := http.Get(url)
		must(err)
		defer r.Body.Close()
		b, err := io.ReadAll(r.Body)
		must(err)
		return string(b)
	}
	mk.Mark("setup", true)
	out := get()
	mk.Mark("one", false)
	out += get()
	mk.Mark("two", false)
	return out
}

func openPath(p string) int {
	const oPath = 0x200000
	fd, err := syscall.Open(p, oPath|syscall.O_CLOEXEC, 0)
	must(err)
	return fd
}

// reopen gets a handle that can not be read, and opens it again for reading.
func reopen(p string) string { return read(fmt.Sprintf("/proc/self/fd/%d", openPath(p))) }

func viaRoot(p string) string { return read("/proc/self/root" + p) }

func viaCwd(p string) string {
	must(os.Chdir(filepath.Dir(p)))
	return read("/proc/self/cwd/" + filepath.Base(p))
}

// inRoot opens "/conf", where the root is a folder that the call names.
func inRoot(dir string) string {
	const openat2, resolveInRoot = 437, 0x10
	how := struct{ flags, mode, resolve uint64 }{syscall.O_RDONLY | syscall.O_CLOEXEC, 0, resolveInRoot}
	name := []byte("/conf\x00")
	fd, _, e := syscall.Syscall6(openat2, uintptr(openPath(dir)), uintptr(unsafe.Pointer(&name[0])),
		uintptr(unsafe.Pointer(&how)), unsafe.Sizeof(how), 0, 0)
	if e != 0 {
		panic(e)
	}
	b, err := io.ReadAll(os.NewFile(fd, "conf"))
	must(err)
	return string(b)
}

// freePort looks for a free port, gives it back, and later talks to whoever listens there.
func freePort(p string) string {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	must(err)
	addr := l.Addr().String()
	must(l.Close())
	must(os.WriteFile(p+".tmp", []byte(addr), 0o644))
	must(os.Rename(p+".tmp", p))
	await(p + ".ready")
	c, err := net.Dial("tcp", addr)
	must(err)
	b, err := io.ReadAll(c)
	must(err)
	return string(b)
}

// exclusive wants to make a file, finds that it is there, and reads it.
func exclusive(p string) string {
	if _, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL|os.O_TRUNC, 0o644); !os.IsExist(err) {
		panic(fmt.Sprint("the file should be there: ", err))
	}
	return read(p)
}

// lockFile does the same with a link, the way lock files are made.
func lockFile(p string) string {
	must(os.WriteFile(p+".tmp", []byte("mine"), 0o644))
	if err := os.Link(p+".tmp", p); !os.IsExist(err) {
		panic(fmt.Sprint("the file should be there: ", err))
	}
	return read(p)
}

// rewritten makes a file, lets somebody outside write into it, and reads it.
func rewritten(p string) string {
	must(os.WriteFile(p, []byte("mine"), 0o644))
	must(os.WriteFile(p+".made", nil, 0o644))
	await(p + ".ready")
	return read(p)
}

func undumpable() {
	const setDumpable = 4
	if _, _, e := syscall.RawSyscall(syscall.SYS_PRCTL, setDumpable, 0, 0); e != 0 {
		panic(e)
	}
}

// hidden forbids others to look at this process, as programs that hold keys do.
func hidden(addr string) string {
	undumpable()
	c, err := net.Dial("tcp", addr)
	must(err)
	b, err := io.ReadAll(c)
	must(err)
	return string(b)
}

// passed reads a file through a descriptor that a client sends.
func passed(sock string) string {
	l, err := net.Listen("unix", sock)
	must(err)
	c, err := l.Accept()
	must(err)
	b, oob := make([]byte, 16), make([]byte, 64)
	_, n, _, _, err := c.(*net.UnixConn).ReadMsgUnix(b, oob)
	must(err)
	ms, err := syscall.ParseSocketControlMessage(oob[:n])
	must(err)
	fds, err := syscall.ParseUnixRights(&ms[0])
	must(err)
	got, err := io.ReadAll(os.NewFile(uintptr(fds[0]), "passed"))
	must(err)
	return string(got)
}

// asked is a server, and its answer depends on what a client sends.
func asked(p string) string {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	must(err)
	must(os.WriteFile(p+".tmp", []byte(l.Addr().String()), 0o644))
	must(os.Rename(p+".tmp", p))
	c, err := l.Accept()
	must(err)
	b, err := io.ReadAll(c)
	must(err)
	return string(b)
}

// heldLink opens a file through a link before a mark and reads it after it.
func heldLink(p string) string {
	mk.Mark("setup", true)
	f, err := os.Open(p)
	must(err)
	mk.Mark("one", false)
	b, err := io.ReadAll(f)
	must(err)
	mk.Mark("two", false)
	return string(b)
}

// chmod learns whether a file is there from a call that is not in the recorder's table.
func chmod(p string) string { return fmt.Sprint(os.Chmod(p, 0o600)) }

// queue asks the kernel for a message queue, which another program may have filled.
func queue(string) string {
	const create = 0o1000 | 0o600
	id, _, e := syscall.Syscall(sysMsgget, 0x7265, create, 0)
	return fmt.Sprint(int(id) >= 0, " ", e)
}

// escape makes a child that asks not to be traced, with the newer of the two calls. The child
// tries to open a file and ends with the error number.
func escape(p string) string {
	const clone3, untraced = 435, 0x00800000
	args := struct{ flags, pidfd, childTid, parentTid, exit, stack, stackSize, tls uint64 }{flags: untraced, exit: uint64(syscall.SIGCHLD)}
	name := append([]byte(p), 0)
	cwd := -100
	pid, _, e := syscall.RawSyscall(clone3, uintptr(unsafe.Pointer(&args)), unsafe.Sizeof(args), 0)
	if e != 0 {
		panic(e)
	}
	if pid == 0 {
		_, _, e := syscall.RawSyscall6(syscall.SYS_OPENAT, uintptr(cwd), uintptr(unsafe.Pointer(&name[0])), 0, 0, 0, 0)
		syscall.RawSyscall(syscall.SYS_EXIT_GROUP, uintptr(e), 0, 0)
	}
	var ws syscall.WaitStatus
	_, err := syscall.Wait4(int(pid), &ws, 0, nil)
	must(err)
	return fmt.Sprintf("child ended with %d, signal %d", ws.ExitStatus(), ws.Signal())
}

//go:noinline
func numbers(yield func(int) bool) {
	for i := range 10 {
		if !yield(i) {
			return
		}
	}
}

// suspended has a function that waits inside an iterator at a mark.
func suspended(string) string {
	next, stop := iter.Pull(iter.Seq[int](numbers))
	defer stop()
	next()
	mk.Mark("setup", true)
	n, _ := next()
	mk.Mark("one", false)
	return fmt.Sprint(n)
}

func main() {
	ways := map[string]func(string) string{"keepalive": keepalive, "reopen": reopen, "root": viaRoot, "cwd": viaCwd,
		"inroot": inRoot, "freeport": freePort, "exclusive": exclusive, "lockfile": lockFile, "rewritten": rewritten,
		"hidden": hidden, "passed": passed, "asked": asked, "heldlink": heldLink, "read": read, "chmod": chmod,
		"queue": queue, "escape": escape, "suspended": suspended, "told": told, "toldlater": toldLater, "replaced": replaced, "caller": caller}
	fmt.Println("result", ways[os.Args[1]](os.Args[2]))
}
