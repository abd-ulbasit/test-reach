//go:build linux && (arm64 || amd64)

package trace

import (
	"fmt"
	"math"
	"os"
	"os/exec"
	"runtime"
	"syscall"
)

// launchArg makes this program its own helper: between fork and exec of the recorded
// command there must be a place to install the system call filter, and Go has none.
const launchArg = "__reach_launch"

// The number is the same on both processors; the flag needs Linux 5.11.
const (
	sysCloseRange     = 436
	closeRangeCloexec = 4
)

// bellArg makes this program the bell: it stops itself once for every byte it reads.
const bellArg = "__reach_bell"

func init() {
	if len(os.Args) == 2 && os.Args[1] == bellArg {
		for b := make([]byte, 1); ; {
			if _, err := os.Stdin.Read(b); err != nil {
				os.Exit(0)
			}
			syscall.Kill(os.Getpid(), syscall.SIGSTOP)
		}
	}
	if len(os.Args) < 3 || os.Args[1] != launchArg {
		return
	}
	// init runs on the main thread, the one the recorder attaches to.
	runtime.LockOSThread()
	err := func() error {
		goPipe := os.NewFile(3, "go")
		if _, err := goPipe.Read(make([]byte, 1)); err != nil {
			return fmt.Errorf("wait for the recorder: %w", err)
		}
		goPipe.Close()
		// What the caller of reach has open besides the three standard files is not for the command.
		if _, _, e := syscall.RawSyscall(sysCloseRange, 3, math.MaxUint32, closeRangeCloexec); e != 0 {
			return fmt.Errorf("keep other open files from the command: %w", e)
		}
		if err := installFilter(); err != nil {
			return err
		}
		return syscall.Exec(os.Args[2], os.Args[3:], os.Environ())
	}()
	fmt.Fprintln(os.Stderr, "reach record: start command:", err)
	os.Exit(127)
}

// launch starts the helper, attaches to it and lets it go on. It must be called from the
// thread that will do all ptrace calls.
func launch(argv, env []string) (int, error) {
	path, err := exec.LookPath(argv[0])
	if err != nil {
		return 0, fmt.Errorf("start %s: %w", argv[0], err)
	}
	self, err := os.Executable()
	if err != nil {
		return 0, fmt.Errorf("start %s: %w", argv[0], err)
	}
	var p [2]int
	if err := syscall.Pipe2(p[:], syscall.O_CLOEXEC); err != nil {
		return 0, fmt.Errorf("start %s: %w", argv[0], err)
	}
	defer syscall.Close(p[0])
	defer syscall.Close(p[1])
	pid, err := syscall.ForkExec(self, append([]string{self, launchArg, path}, argv...), &syscall.ProcAttr{
		Env: env, Files: []uintptr{0, 1, 2, uintptr(p[0])}})
	if err != nil {
		return 0, fmt.Errorf("start %s: %w", argv[0], err)
	}
	const opts = syscall.PTRACE_O_TRACECLONE | syscall.PTRACE_O_TRACEFORK | syscall.PTRACE_O_TRACEVFORK |
		syscall.PTRACE_O_TRACEVFORKDONE | syscall.PTRACE_O_TRACEEXEC | oTraceSeccomp | oExitKill
	if err := ptrace(ptraceSeize, pid, 0, opts); err != nil {
		syscall.Kill(pid, syscall.SIGKILL)
		return 0, fmt.Errorf("start %s: attach (ptrace not allowed here?): %w", argv[0], err)
	}
	if _, err := syscall.Write(p[1], []byte{1}); err != nil {
		syscall.Kill(pid, syscall.SIGKILL)
		return 0, fmt.Errorf("start %s: %w", argv[0], err)
	}
	return pid, nil
}
