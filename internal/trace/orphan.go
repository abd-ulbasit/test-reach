//go:build linux && (arm64 || amd64)

package trace

import (
	"maps"
	"slices"
	"time"
)

// A new process stops before its first instruction, and goes on once its parent has reported it.
// Either can be seen first. A parent that is killed in between never reports.

// adoptOrphans takes in the new processes whose parent is gone. Without this they stay stopped for
// ever, hold all files they got from the parent, and no record says that they did not run.
func (t *tracer) adoptOrphans() {
	for _, pid := range t.unreported() {
		parent, ok := statusValue(pid, "PPid", 10)
		if ok && t.threads[int(parent)] == nil {
			t.adopt(pid)
		}
	}
}

// unreported lists the new processes that wait for their parent's report. New threads are not in
// it: they end with their process.
func (t *tracer) unreported() []int {
	var out []int
	for _, tid := range slices.Sorted(maps.Keys(t.early)) {
		if status(tid, "Tgid") == tid {
			out = append(out, tid)
		}
	}
	return out
}

func (t *tracer) adopt(pid int) {
	first := t.early[pid]
	delete(t.early, pid)
	sp := t.newSpace(pid)
	t.load(sp, &space{}, nil)
	sp.proc.Stick("its parent was killed while it started this process: what it had done to it is unknown")
	t.threads[pid] = &thread{tid: pid, sp: sp, adopted: true}
	t.handle(pid, first)
}

// unfinished reports whether the loop must go on. A process that was just being started when the
// command ended gets a moment to be reported, or the last record would have a warning for nothing.
func (t *tracer) unfinished() bool {
	return !t.done || len(t.unreported()) > 0 && time.Since(t.doneAt) < stopLimit
}
