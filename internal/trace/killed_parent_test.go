//go:build linux

package trace_test

import (
	"fmt"
	"strings"
	"testing"
)

// For: a program whose parent is killed while it starts it. It must neither stay stopped for ever
// nor run without an entry. Here the moment comes by luck; orphan_test.go makes it by hand.
func TestProgramsOfAKilledParentGoOn(t *testing.T) {
	r := newRun(t)
	r.record(nil, r.armed("orphan"))
	_, last, _ := strings.Cut(r.out, "ran ")
	var ran, noted int
	if _, err := fmt.Sscan(last, &ran); err != nil || ran < 160 {
		t.Fatalf("%d programs ran: %v\n%s", ran, err, r.out)
	}
	for _, p := range procs(r.recs[0], "echo") {
		noted += p.Merged
	}
	if noted != ran {
		t.Errorf("%d programs ran, the record knows of %d", ran, noted)
	}
}
