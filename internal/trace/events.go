//go:build linux && (arm64 || amd64)

package trace

import (
	"maps"
	"syscall"
	"time"
)

// handle deals with one report about one thread.
func (t *tracer) handle(tid int, ws syscall.WaitStatus) {
	th := t.thread(tid)
	if ws.Exited() || ws.Signaled() {
		if tid == t.root {
			t.done, t.doneAt, t.rootExit = true, time.Now(), ws.ExitStatus()
			if ws.Signaled() {
				t.rootExit = 128 + int(ws.Signal())
			}
		}
		delete(t.early, tid)
		if th != nil && th.sp.prog != nil && tid == th.sp.tgid && ws.Signaled() && ws.Signal() == syscall.SIGTRAP {
			t.lost(th, "the program died of SIGTRAP")
		}
		t.drop(tid)
		t.adoptOrphans()
		return
	}
	if !ws.Stopped() {
		return
	}
	ev := int(ws) >> 16
	if th == nil {
		if ev != syscall.PTRACE_EVENT_EXEC {
			t.early[tid] = ws
			t.adoptOrphans()
			return
		}
		th = &thread{tid: tid, ready: true}
	}
	th.held, th.group = false, false
	switch ev {
	case syscall.PTRACE_EVENT_CLONE, syscall.PTRACE_EVENT_FORK, syscall.PTRACE_EVENT_VFORK:
		t.born(th, ev)
	case syscall.PTRACE_EVENT_VFORK_DONE:
		th.vfork = false
		t.resume(th, 0)
	case syscall.PTRACE_EVENT_EXEC:
		t.exec(tid)
	case eventSeccomp:
		t.syscall(th)
		t.resume(th, 0)
	case eventStop:
		th.ready = true
		s := ws.StopSignal()
		th.group = s == syscall.SIGSTOP || s == syscall.SIGTSTP || s == syscall.SIGTTIN || s == syscall.SIGTTOU
		t.resume(th, 0)
	case 0:
		sig := ws.StopSignal()
		if sig == syscall.SIGTRAP && t.trap(th) {
			t.resume(th, 0)
			return
		}
		t.resume(th, int(sig))
	default:
		t.warn("unknown ptrace event %d from thread %d", ev, tid)
		t.resume(th, 0)
	}
}

// born takes in a new thread or process. It is stopped until this is done.
func (t *tracer) born(parent *thread, ev int) {
	tid, err := eventMsg(parent.tid)
	if err != nil {
		t.warn("new child of thread %d can not be named: %v", parent.tid, err)
		t.resume(parent, 0)
		return
	}
	if o := t.threads[tid]; o != nil && o.adopted {
		// It was started as the child of somebody else, who had ended.
		parent.sp.proc.Stick("started process %d as the child of another one: what the two share is not followed", tid)
		t.resume(parent, 0)
		return
	}
	th := &thread{tid: tid}
	switch {
	case ev == syscall.PTRACE_EVENT_CLONE && status(tid, "Tgid") == parent.sp.tgid:
		th.sp = parent.sp
	case sharesMemory(parent.tid, tid, ev):
		th.sp = parent.sp // it will exec soon, and until then changes the parent's memory
	default:
		th.sp = t.fork(parent.sp, tid)
	}
	parent.vfork = ev == syscall.PTRACE_EVENT_VFORK
	t.threads[tid] = th
	if ws, ok := t.early[tid]; ok {
		delete(t.early, tid)
		t.handle(tid, ws)
	}
	t.resume(parent, 0)
}

func sharesMemory(a, b, ev int) bool {
	const kcmpVM = 1
	r, _, e := syscall.Syscall6(sysKcmp, uintptr(a), uintptr(b), kcmpVM, 0, 0, 0)
	if e != 0 {
		return ev == syscall.PTRACE_EVENT_VFORK
	}
	return r == 0
}

// fork makes the space of a child that got a copy of its parent's memory. Traps that are
// gone in the parent are gone in the copy too, so they are written again.
func (t *tracer) fork(from *space, tid int) *space {
	sp := t.newSpace(tid)
	sp.prog, sp.bias = from.prog, from.bias
	if from.proc != nil {
		sp.proc = t.book.Fork(from.proc)
	}
	for i := range from.restored {
		sp.restored[i] = true
	}
	maps.Copy(sp.watched, from.watched)
	t.rearm(sp)
	return sp
}
