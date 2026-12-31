//go:build linux && (arm64 || amd64)

package trace

import (
	"syscall"
	"time"

	"testreach/internal/record"
)

const stopLimit = 5 * time.Second

// progressMark moves a pending mark on. It is called after every event.
func (t *tracer) progressMark() error {
	m := &t.marker
	if !m.stopping {
		if !m.due() || t.vforking() && time.Since(m.queue[0].at) < stopLimit {
			return nil
		}
		m.stopping, m.stopAt = true, time.Now()
		for _, th := range t.threads {
			if th.sp.prog == nil || th.held {
				continue
			}
			if err := ptrace(ptraceInterrupt, th.tid, 0, 0); err != nil && err != syscall.ESRCH {
				t.warn("stop thread %d: %v", th.tid, err)
			}
		}
	}
	for _, th := range t.threads {
		if th.sp.prog != nil && !th.held {
			if time.Since(m.stopAt) < stopLimit {
				return nil
			}
			th.sp.proc.Stick("thread %d did not stop for a mark: what it was running is unknown", th.tid)
		}
	}
	if len(t.unreported()) > 0 && time.Since(m.stopAt) < stopLimit {
		return nil
	}
	return t.mark()
}

// vforking reports whether an armed process waits in the kernel for a child. It can not be
// stopped there, and the child must run for it to leave.
func (t *tracer) vforking() bool {
	for _, th := range t.threads {
		if th.vfork && th.sp.prog != nil {
			return true
		}
	}
	return false
}

// mark writes the record while every armed thread is stopped, and starts the next one.
func (t *tracer) mark() error {
	m := &t.marker
	req := m.queue[0]
	m.queue = m.queue[1:]
	spaces := t.armedSpaces()
	live := make([][]string, len(spaces))
	for i, a := range spaces {
		live[i] = t.running(a.sp, a.threads)
	}
	status := record.Status(req.Status)
	if status == "" {
		status = record.Unknown
	}
	name := req.Name
	err := t.cut(name, status, req.Setup)
	for i, a := range spaces {
		a.sp.proc.Live(live[i]...)
		t.rearm(a.sp)
	}
	// A file opened earlier can be read without any further call, so it counts again.
	seen := map[*space]bool{}
	for _, th := range t.threads {
		if !seen[th.sp] && th.sp.proc != nil {
			t.openFiles(th.sp, false)
		}
		seen[th.sp] = true
	}
	m.since, m.stopping = time.Now(), false
	for _, th := range t.threads {
		if th.held {
			t.resume(th, th.sig)
		}
	}
	if err != nil {
		req.reply <- Reply{Error: err.Error()}
		return err
	}
	req.reply <- Reply{}
	return nil
}

type armed struct {
	sp      *space
	threads []int
}

func (t *tracer) armedSpaces() (out []armed) {
	at := map[*space]int{}
	for tid, th := range t.threads {
		if th.sp.prog == nil {
			continue
		}
		i, ok := at[th.sp]
		if !ok {
			i = len(out)
			at[th.sp], out = i, append(out, armed{sp: th.sp})
		}
		if th.held {
			out[i].threads = append(out[i].threads, tid)
		}
	}
	return out
}
