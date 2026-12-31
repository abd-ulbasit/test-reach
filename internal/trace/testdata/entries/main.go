// entries does one thing per run that must leave an entry or a warning in the record. The
// first argument says which.
package main

import (
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"runtime"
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

func await(p string) {
	for {
		if _, err := os.Stat(p); err == nil {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func open(p string, flags int) int {
	fd, err := syscall.Open(p, flags|syscall.O_CLOEXEC, 0o644)
	must(err)
	return fd
}

func opath(p string) string {
	const oPath = 0x200000
	open(p, oPath)
	return "ok"
}

func create(p string) string {
	open(p, syscall.O_WRONLY|syscall.O_CREAT)
	return "ok"
}

func writeOld(p string) string {
	open(p, syscall.O_WRONLY)
	return "ok"
}

func badName(string) string {
	_, _, e := syscall.Syscall6(syscall.SYS_OPENAT, cwd, 1, 0, 0, 0, 0)
	return fmt.Sprint(e)
}

func mkdirOver(p string) string {
	if err := syscall.Mkdir(p, 0o755); err != syscall.EEXIST {
		panic(err)
	}
	return read(p)
}

func exchange(p string) string {
	const exchangeFlag = 2
	_, _, e := syscall.Syscall6(sysRenameat2, cwd, ptr(p), cwd, ptr(p+".other"), exchangeFlag, 0)
	return fmt.Sprint(e)
}

// exclusive wants to make a file and finds that it is there.
func exclusive(p string) string {
	_, err := syscall.Open(p, syscall.O_WRONLY|syscall.O_CREAT|syscall.O_EXCL, 0o644)
	if err != syscall.EEXIST {
		panic(err)
	}
	return "ok"
}

//go:noinline
func work() { done++ }

var done int

// forkRuns enters a function, and then a copy of this process enters it before the next mark.
func forkRuns(string) string {
	mk.Mark("setup", true)
	work() // its trap is gone now, until the next mark
	pid, _, e := syscall.RawSyscall6(syscall.SYS_CLONE, uintptr(syscall.SIGCHLD), 0, 0, 0, 0, 0)
	if e != 0 {
		panic(e)
	}
	if pid == 0 {
		work()
		syscall.RawSyscall(syscall.SYS_EXIT_GROUP, 0, 0, 0)
	}
	_, err := syscall.Wait4(int(pid), nil, 0, nil)
	must(err)
	mk.Mark("one", false)
	return "ok"
}

// held keeps p open over two marks while change takes its name away, and then reads it.
func held(p string, change func()) string {
	mk.Mark("setup", true)
	f, err := os.Open(p)
	must(err)
	change()
	mk.Mark("one", false)
	mk.Mark("two", false)
	b, err := io.ReadAll(f)
	must(err)
	return string(b)
}

func goneOld(p string) string { return held(p, func() { must(os.Remove(p)) }) }

func goneMade(p string) string {
	must(os.WriteFile(p, []byte("made"), 0o644))
	return held(p, func() { must(os.Remove(p)) })
}

func overMade(p string) string {
	must(os.WriteFile(p, []byte("made"), 0o644))
	return held(p, func() {
		must(os.WriteFile(p+".tmp", []byte("new"), 0o644))
		must(os.Rename(p+".tmp", p))
	})
}

// oldOver puts a file that was there before in the place of one that the run made.
func oldOver(p string) string {
	must(os.WriteFile(p, []byte("made"), 0o644))
	must(os.Rename(p+".old", p))
	return read(p)
}

// remade makes a file and removes it. Somebody outside then makes one with that name.
func remade(p string) string {
	must(os.WriteFile(p, []byte("mine"), 0o644))
	must(os.Remove(p))
	must(os.WriteFile(p+".removed", nil, 0o644))
	await(p + ".ready")
	return read(p)
}

func readWrite(p string) string {
	mk.Mark("setup", true)
	f, err := os.OpenFile(p, os.O_RDWR, 0)
	must(err)
	mk.Mark("one", false)
	mk.Mark("two", false)
	b, err := io.ReadAll(f)
	must(err)
	return string(b)
}

func watch(dir string) {
	fd, err := syscall.InotifyInit1(syscall.IN_CLOEXEC)
	must(err)
	_, err = syscall.InotifyAddWatch(fd, dir, syscall.IN_CREATE)
	must(err)
}

// asleep makes a copy of this process that does nothing but sleep, and then ends. The copy
// makes the file up first, if there is one. The parent waits for its end if flags says so (vfork).
func asleep(flags uintptr, seconds int64, up *byte) int {
	long := syscall.Timespec{Sec: seconds}
	pid, _, e := syscall.RawSyscall6(syscall.SYS_CLONE, flags|uintptr(syscall.SIGCHLD), 0, 0, 0, 0, 0)
	if e != 0 {
		panic(e)
	}
	if pid == 0 {
		if up != nil {
			syscall.RawSyscall6(syscall.SYS_OPENAT, cwd, uintptr(unsafe.Pointer(up)), syscall.O_CREAT, 0o644, 0, 0)
		}
		syscall.RawSyscall(syscall.SYS_NANOSLEEP, uintptr(unsafe.Pointer(&long)), 0, 0)
		syscall.RawSyscall(syscall.SYS_EXIT_GROUP, 0, 0, 0)
	}
	return int(pid)
}

func watchFork(dir string) string {
	watch(dir)
	mk.Mark("setup", true)
	pid := asleep(0, 60, nil)
	mk.Mark("one", false)
	mk.Mark("two", false)
	must(syscall.Kill(pid, syscall.SIGKILL))
	return "ok"
}

func watchExec(dir string) string {
	watch(dir)
	mk.Mark("setup", true)
	c := exec.Command(os.Args[0], "sleep", "")
	out, err := c.StdoutPipe()
	must(err)
	must(c.Start())
	_, err = out.Read(make([]byte, 1)) // it is running the new program
	must(err)
	mk.Mark("one", false)
	must(c.Process.Kill())
	c.Wait()
	return "ok"
}

func sleep(string) string {
	fmt.Println("asleep")
	time.Sleep(time.Minute)
	return "ok"
}

// stuck waits in the kernel for a child, as after vfork, for longer than a mark waits. up
// appears when it waits.
func stuck(up string) string {
	const vfork = 0x4000
	name, err := syscall.BytePtrFromString(up)
	must(err)
	asleep(vfork, 13, name)
	return "ok"
}

// untraced makes a child that asks not to be traced. The child only ends.
func untraced(string) string {
	const flag = 0x00800000
	pid, _, e := syscall.RawSyscall6(syscall.SYS_CLONE, flag|uintptr(syscall.SIGCHLD), 0, 0, 0, 0, 0)
	if e != 0 {
		panic(e)
	}
	if pid == 0 {
		syscall.RawSyscall(syscall.SYS_EXIT_GROUP, 0, 0, 0)
	}
	_, err := syscall.Wait4(int(pid), nil, 0, nil)
	must(err)
	return "ok"
}

// dies hits a trap of its own with no handler for it.
func dies(string) string {
	var byDefault [4]uint64
	syscall.RawSyscall6(syscall.SYS_RT_SIGACTION, uintptr(syscall.SIGTRAP), uintptr(unsafe.Pointer(&byDefault)), 0, 8, 0, 0)
	runtime.Breakpoint()
	return "still alive"
}

func ring(string) string {
	syscall.Syscall(sysIoUringSetup, 0, 0, 0)
	return "ok"
}

func statmount(string) string {
	syscall.Syscall(sysStatmount, 0, 0, 0)
	return "ok"
}

// afterExec does something that is not followed and then becomes another program.
func afterExec(string) string {
	ring("")
	must(syscall.Exec(os.Args[0], []string{os.Args[0], "marks", ""}, os.Environ()))
	return ""
}

func marks(string) string {
	mk.Mark("setup", true)
	mk.Mark("one", false)
	return "ok"
}

// udp talks to a port on which this program listens with TCP.
func udp(string) string {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	must(err)
	c, err := net.Dial("udp", l.Addr().String())
	must(err)
	c.Close()
	return l.Addr().String()
}

// farAway calls another machine at a port on which this program listens.
func farAway(string) string {
	l, err := net.Listen("tcp", "0.0.0.0:0")
	must(err)
	_, port, err := net.SplitHostPort(l.Addr().String())
	must(err)
	addr := "192.0.2.1:" + port // an address for documentation: nobody has it
	net.DialTimeout("tcp", addr, 100*time.Millisecond)
	return addr
}

func unanswered(string) string {
	for _, addr := range []string{"127.0.0.1:9", "127.255.255.255:9"} {
		if _, err := net.DialTimeout("tcp", addr, time.Second); err == nil {
			panic(addr)
		}
	}
	return "ok"
}

func noSocket(p string) string {
	if _, err := net.Dial("unix", p); err == nil {
		panic("somebody is there")
	}
	return "ok"
}

func relativeSocket(dir string) string {
	must(os.Chdir(dir))
	l, err := net.Listen("unix", "s")
	must(err)
	c, err := net.Dial("unix", "s")
	must(err)
	c.Close()
	l.Close()
	return "ok"
}

func main() {
	ways := map[string]func(string) string{"opath": opath, "create": create, "writeold": writeOld, "environ": environ,
		"badname": badName, "mkdirover": mkdirOver, "exchange": exchange, "goneold": goneOld, "gonemade": goneMade,
		"overmade": overMade, "oldover": oldOver, "remade": remade, "readwrite": readWrite, "watchfork": watchFork,
		"watchexec": watchExec, "sleep": sleep, "stuck": stuck, "dies": dies, "ring": ring, "statmount": statmount,
		"afterexec": afterExec, "marks": marks, "udp": udp, "faraway": farAway, "unanswered": unanswered,
		"nosocket": noSocket, "relsocket": relativeSocket, "calls": calls, "exclusive": exclusive, "forkrun": forkRuns, "untraced": untraced}
	fmt.Println("result", ways[os.Args[1]](os.Args[2]))
}

func environ(string) string { return fmt.Sprint(len(read("/proc/self/environ")) > 0) }
