//go:build linux && (arm64 || amd64)

package trace

import (
	"os"
	"strconv"
	"syscall"
	"time"

	"testreach/internal/record"
	"testreach/internal/trace/arm"
	"testreach/internal/trace/book"
)

// space is one address space: a process, plus a child that borrows it until it execs.
type space struct {
	tgid     int
	mem      *os.File
	prog     *program        // nil: not looked inside
	bias     uint64          // where the program was loaded, minus where it was linked
	proc     *book.Proc      // nil: the recorder's own helper, not recorded
	restored map[int]bool    // functions whose trap is gone until the next mark
	watched  map[string]bool // paths it asked to be told about
}

// ending reports whether the process has given its memory back already. It runs no more code of
// its own then, so nothing is lost if that memory can not be read or written.
func (sp *space) ending() bool {
	_, err := os.Readlink("/proc/" + strconv.Itoa(sp.tgid) + "/exe")
	return err != nil
}

type program struct {
	id string
	ix *arm.Index
}

type thread struct {
	tid   int
	sp    *space
	ready bool // its first stop was seen
	held  bool // stopped until the mark is done
	group bool // stopped by a job control signal
	sig   int  // signal to deliver when it goes on
	// vfork: the thread is blocked in the kernel until its child execs.
	vfork bool
	// script is the file named in the exec call this thread is making.
	script *pendingFile
	// adopted: taken in without a report of its parent.
	adopted bool
}

type event struct {
	tid int
	ws  syscall.WaitStatus
}

type tracer struct {
	opts     Options
	self     fileID // the reach binary
	sock     string
	book     *book.Book
	threads  map[int]*thread
	early    map[int]syscall.WaitStatus // stops of threads whose creation is not reported yet
	programs map[string]*program        // by the armed file's hash
	files    *files
	made     made
	written  made                              // every path a recorded process could have written content to
	gone     map[inode]bool                    // files that lost their name: was it a recorded process that made them?
	through  map[string]map[string]record.File // for an opened file, the paths with links that led to it
	net      network
	marker   marker
	root     int // pid of the command
	rootExit int
	done     bool
	doneAt   time.Time
}

// warn reports something lost that belongs to no process.
func (t *tracer) warn(format string, a ...any) { t.book.Warn(format, a...) }

func (t *tracer) thread(tid int) *thread { return t.threads[tid] }

// resume lets a stopped thread go on, or holds it while a mark is being made.
func (t *tracer) resume(th *thread, sig int) {
	th.sig = sig
	if t.marker.stopping && th.sp.prog != nil {
		th.held = true
		return
	}
	req := syscall.PTRACE_CONT
	if th.group {
		req, th.sig = ptraceListen, 0
	}
	th.held = false
	if err := ptrace(req, th.tid, 0, uintptr(th.sig)); err != nil && err != syscall.ESRCH {
		t.warn("continue thread %d: %v", th.tid, err)
	}
	th.sig = 0
}

func (t *tracer) newSpace(tgid int) *space {
	mem, err := openMem(tgid)
	if err != nil {
		t.warn("open memory of process %d: %v", tgid, err)
	}
	return &space{tgid: tgid, mem: mem, restored: map[int]bool{}, watched: map[string]bool{}}
}

// drop forgets a thread. When it was the last one of its process, the process has ended.
func (t *tracer) drop(tid int) {
	th := t.threads[tid]
	if th == nil {
		return
	}
	delete(t.threads, tid)
	sp := th.sp
	for _, o := range t.threads {
		if o.sp == sp {
			return
		}
	}
	sp.proc.End()
	if sp.mem != nil {
		sp.mem.Close()
	}
}
