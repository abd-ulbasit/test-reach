package report

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"testreach/bench/internal/change"
	"testreach/bench/internal/run"
)

func result(id string, failed, missed []string) run.Result {
	return run.Result{Change: change.Change{ID: id, Project: "p", Kind: "k"}, Status: "ok", Tests: 4,
		Selected: []string{"A"}, Failed: failed, Missed: missed}
}

func text(rep Report) string {
	var b strings.Builder
	rep.Text(&b)
	return b.String()
}

func TestCountsAndWords(t *testing.T) {
	rep := Build(nil, []run.Result{
		result("1", nil, nil), result("2", []string{"A"}, nil), result("3", []string{"A", "B"}, []string{"B"}),
		{Change: change.Change{ID: "4", Project: "p", Kind: "k"}, Status: "nocompile"},
	})
	total := rep.Random[0]
	if total.Kind != "p: TOTAL" || total.Changes != 3 || total.NoCompile != 1 || total.Broke != 2 ||
		total.WrongSkips != 1 || total.Failed != 3 || total.Missed != 1 || total.Selected != 3 || total.Tests != 12 {
		t.Fatalf("%+v", total)
	}
	out := text(rep)
	if !strings.Contains(out, "1 of 2 missed, so the true rate can still be up to 97.5% for this mix of changes") {
		t.Fatal(out)
	}
	for _, banned := range []string{"0% risk", "safe"} {
		if strings.Contains(out, banned) {
			t.Errorf("the report says %q", banned)
		}
	}
	if rep.Bad() == "" {
		t.Error("a wrong skip must fail the run")
	}
}

func TestNothingBrokeSaysNothing(t *testing.T) {
	out := text(Build(nil, []run.Result{result("1", nil, nil)}))
	if !strings.Contains(out, "says nothing about the miss rate") {
		t.Fatal(out)
	}
}

func TestTrapsTeethGapsAndErrors(t *testing.T) {
	trap := result("t", []string{"A"}, nil)
	trap.Change.Trap, trap.Change.Expect = true, []string{"A"}
	trap.Without = map[string][]string{"file": {"A"}}
	gap := result("g", []string{"B"}, []string{"B"})
	gap.Change.Trap, gap.Change.Expect, gap.Change.Gap = true, []string{"B"}, "gap"
	// What the whole rule misses already does not show that a row matters.
	gap.Without = map[string][]string{"link": {"B"}}
	rep := Build(nil, []run.Result{trap, gap})
	if rep.Bad() != "" || len(rep.Gaps) != 1 || !rep.Traps[0].AsWritten {
		t.Fatal(rep.Bad(), rep.Gaps, rep.Traps)
	}
	out := text(rep)
	if !strings.Contains(out, "link            not tested") || !strings.Contains(out, "file            noticed by 1") {
		t.Fatal(out)
	}
	trap.Failed = []string{"B"}
	if odd := Build(nil, []run.Result{trap}); odd.Bad() == "" {
		t.Error("a trap that breaks another test must fail the run")
	}
	bad := run.Result{Change: change.Change{ID: "e"}, Status: "error", Error: "no plan"}
	if failed := Build(nil, []run.Result{bad}); failed.Bad() == "" {
		t.Error("an error must fail the run")
	}
}

func TestLedgerAddsUpEveryRunOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ledger.jsonl")
	add := func(tool string, r run.Result) {
		if err := Add(path, Key{Seed: "1", Tool: tool, Bench: "b"}, "d", r); err != nil {
			t.Fatal(err)
		}
	}
	add("old", result("p-1-0000", []string{"A"}, []string{"A"}))
	add("new", result("p-1-0000", []string{"A"}, nil))
	add("new", result("p-1-0000", nil, nil)) // the same change again counts once, and stays broken
	add("new", result("p-1-0001", []string{"A"}, nil))
	add("new", result("p-1-0002", nil, nil))
	trap := result("trap-x", []string{"A"}, []string{"A"})
	trap.Change.Trap = true
	add("new", trap)
	sum, err := ReadLedger(path)
	if err != nil || sum.Versions != 2 || sum.Changes != 4 || sum.Broke != 3 || sum.Missed != 1 {
		t.Fatal(sum, err)
	}
	os.WriteFile(path, []byte("not a line\n"), 0o644)
	if _, err := ReadLedger(path); err == nil {
		t.Fatal("a line that cannot be read could hold a miss")
	}
}
