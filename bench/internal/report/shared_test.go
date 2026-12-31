package report

import (
	"path/filepath"
	"strings"
	"testing"

	"testreach/bench/internal/run"
)

// A test that breaks on what another one left in a shared server, and was skipped, is a wrong
// skip like any other.
func TestSharedServersAreJudged(t *testing.T) {
	r := result("k-1", nil, nil)
	r.Shared = &run.Shared{Failed: []string{"B"}, Selected: 0, Missed: []string{"B"}, Outputs: map[string]string{"B": "go away"}}
	rep := Build(nil, []run.Result{r})
	if rep.Bad() == "" || len(rep.WrongSkips) != 1 || rep.WrongSkips[0].Output != "go away" {
		t.Fatalf("bad %q, wrong skips %+v", rep.Bad(), rep.WrongSkips)
	}
	if out := text(rep); !strings.Contains(out, "p: TOTAL, when all tests share the servers, so that all run or none: 0.0% selected. 1 of 1 missed") {
		t.Fatal(out)
	}
	path := filepath.Join(t.TempDir(), "ledger")
	if err := Add(path, Key{Seed: "1"}, "today", r); err != nil {
		t.Fatal(err)
	}
	if sum, err := ReadLedger(path); err != nil || sum.Broke != 1 || sum.Missed != 1 {
		t.Fatalf("ledger %+v, %v", sum, err)
	}
}

// The trap that only works with shared servers must break its test there and nowhere else.
func TestSharedTrap(t *testing.T) {
	for _, c := range []struct {
		name      string
		failed    []string // with servers of its own
		shared    *run.Shared
		asWritten bool
		bad       bool
	}{
		{"breaks with shared servers and is caught", nil, &run.Shared{Failed: []string{"B"}, Selected: 4}, true, false},
		{"breaks and is missed", nil, &run.Shared{Failed: []string{"B"}, Missed: []string{"B"}}, true, true},
		{"breaks nothing", nil, &run.Shared{}, false, true},
		{"breaks another test", nil, &run.Shared{Failed: []string{"A"}, Selected: 4}, false, true},
		{"breaks only sometimes", nil, &run.Shared{Failed: []string{"B"}, Unconfirmed: []string{"C"}, Selected: 4}, false, true},
		{"breaks with fresh servers too", []string{"B"}, &run.Shared{Failed: []string{"B"}, Selected: 4}, false, true},
		{"was not run with shared servers", nil, nil, false, true},
	} {
		r := result("t", c.failed, nil)
		r.Change.Trap, r.Change.Shared, r.Change.Expect, r.Shared = true, true, []string{"B"}, c.shared
		rep := Build(nil, []run.Result{r})
		if rep.Traps[0].AsWritten != c.asWritten || (rep.Bad() != "") != c.bad {
			t.Errorf("%s: as written %v, bad %q", c.name, rep.Traps[0].AsWritten, rep.Bad())
		}
	}
}

// Without an answer all tests run and nothing can be missed. Such a change must be named, and it
// must not make the rate of misses look better, here and in the ledger.
func TestNoAnswerDoesNotCount(t *testing.T) {
	r := result("k-1", []string{"A"}, nil)
	r.NoAnswer = "it crashed"
	r.Shared = &run.Shared{Failed: []string{"A"}, Selected: 4, NoAnswer: "it crashed again"}
	rep := Build(nil, []run.Result{r})
	for _, row := range rep.Random {
		if row.Broke != 0 || row.Shared.Broke != 0 {
			t.Errorf("%s: %d and %d changes count as broken and caught", row.Kind, row.Broke, row.Shared.Broke)
		}
	}
	if out := text(rep); !strings.Contains(out, "it crashed\n") || !strings.Contains(out, "shared servers: it crashed again") {
		t.Errorf("the report does not say it:\n%s", out)
	}
	path := filepath.Join(t.TempDir(), "ledger")
	if err := Add(path, Key{Seed: "1"}, "today", r); err != nil {
		t.Fatal(err)
	}
	if sum, err := ReadLedger(path); err != nil || sum.Broke != 0 || sum.Changes != 1 {
		t.Errorf("ledger %+v, %v", sum, err)
	}
}
