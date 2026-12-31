package run

import (
	"os"
	"path/filepath"
	"testing"
)

const (
	passes    = `true`
	breaks    = `echo boom; exit 1`
	firstOnly = `[ $((N % 2)) = 0 ]` // fails in the first of two runs of all tests
)

// For: Missed and MissedUnconfirmed built from the wrong list, a failure that happened once
// called confirmed, skipped tests listed as selected, and both shared lists swapped.
func TestWrongSkipsAreListed(t *testing.T) {
	t.Parallel()
	g := newRig(t, "TestBroken", breaks, "TestOnce", firstOnly, "TestFine", passes)
	g.plan("isolated", "TestFine")
	g.plan("shared", "TestFine")
	r := g.judged()
	same(t, "Failed", r.Failed, "TestBroken")
	same(t, "Unconfirmed", r.Unconfirmed, "TestOnce")
	same(t, "Selected", r.Selected, "TestFine")
	same(t, "Missed", r.Missed, "TestBroken")
	same(t, "MissedUnconfirmed", r.MissedUnconfirmed, "TestOnce")
	if r.Tests != 3 || r.NoAnswer != "" || r.Reduced || r.Outputs["TestBroken"] == "" {
		t.Errorf("tests %d, no answer %q, reduced %v, outputs %q", r.Tests, r.NoAnswer, r.Reduced, r.Outputs)
	}
	s := r.Shared
	if s == nil {
		t.Fatal("no shared run")
	}
	same(t, "Shared.Failed", s.Failed, "TestBroken")
	same(t, "Shared.Unconfirmed", s.Unconfirmed, "TestOnce")
	same(t, "Shared.Missed", s.Missed, "TestBroken")
	same(t, "Shared.MissedUnconfirmed", s.MissedUnconfirmed, "TestOnce")
	if s.Selected != 1 || s.Outputs["TestBroken"] == "" {
		t.Errorf("shared: %d selected, outputs %q", s.Selected, s.Outputs)
	}
}

// For: the two runs made with the wrong kind of servers, the shared plan asked with the isolated
// settings, and the line about shared servers not being tried.
func TestOnlySharedServersBreakIt(t *testing.T) {
	t.Parallel()
	g := newRig(t, "TestLeaves", `touch "$S/server"`, "TestNeedsClean", `[ ! -e "$S/server" ]`)
	g.plan("isolated")
	g.plan("shared", "TestNeedsClean")
	g.plan("shared-shared-server")
	r := g.judged()
	same(t, "Failed with servers of its own", r.Failed)
	if r.Shared == nil {
		t.Fatal("no shared run")
	}
	same(t, "Shared.Failed", r.Shared.Failed, "TestNeedsClean")
	same(t, "Shared.Missed", r.Shared.Missed)
	same(t, "Without shared-server", r.Without[rowShared], "TestNeedsClean")
}

// For: a tool that fails counted as "all selected" without saying so in NoAnswer, or counted as
// "nothing selected".
func TestNoAnswerIsRecorded(t *testing.T) {
	t.Parallel()
	g := newRig(t, "TestBroken", breaks, "TestFine", passes)
	r := g.judged()
	if r.NoAnswer == "" {
		t.Error("NoAnswer is empty")
	}
	same(t, "Selected", r.Selected, "TestBroken", "TestFine")
	same(t, "Missed", r.Missed)
	if r.Shared == nil || r.Shared.Selected != 2 || r.Shared.NoAnswer == "" {
		t.Errorf("shared: %+v", r.Shared)
	}
	plan, err := os.ReadFile(filepath.Join(g.raw, "plan.json"))
	if err != nil || string(plan) != r.NoAnswer {
		t.Errorf("plan.json holds %q: %v", plan, err)
	}
}

// For: a plan that says everything runs and still skips tests being accepted, and the reasons
// for running everything being lost.
func TestEverything(t *testing.T) {
	t.Parallel()
	g := newRig(t, "TestBroken", breaks, "TestFine", passes)
	g.fullPlan("isolated", []string{"why"}, "TestFine")
	if _, err := g.compared(); err == nil {
		t.Error("a plan that says everything runs but skips a test was accepted")
	}
	g.fullPlan("isolated", []string{"why"}, "TestBroken", "TestFine")
	same(t, "Everything", g.judged().Everything, "why")
}
