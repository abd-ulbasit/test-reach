package book

import (
	"math/rand"
	"reflect"
	"testing"
	"time"

	"testreach/internal/record"
)

func TestCutMergesShortProcesses(t *testing.T) {
	seed := time.Now().UnixNano()
	t.Log("seed", seed)
	rng := rand.New(rand.NewSource(seed))
	var want *record.Record
	for round := range 50 {
		b := New("r", Begin{})
		id := b.Program(record.Program{Path: "/x", SHA256: "s"})
		long := b.Start(id, "/x", "s", nil)
		names := []string{"a", "b", "c", "d"}
		var short []*Proc
		for range names {
			short = append(short, b.Start(id, "/x", "s", nil))
		}
		for _, i := range rng.Perm(len(names)) {
			short[i].Hit(names[i])
			short[i].File(record.File{Op: record.Stat, Path: "/f"}, nil)
			short[i].End()
		}
		long.Hit("z")
		rec := b.Cut("one", record.Pass, false, 0)
		if len(rec.Procs) != 2 || rec.Procs[1].Merged != 4 || len(rec.Procs[1].Hit) != 4 || len(rec.Procs[1].Files) != 1 {
			t.Fatalf("round %d: %+v", round, rec.Procs)
		}
		rec.Procs[1].ID = 0 // which one comes first is free
		if want != nil && !reflect.DeepEqual(want.Procs, rec.Procs) {
			t.Fatalf("round %d differs: %+v", round, rec.Procs)
		}
		want = rec
		next := b.Cut("two", record.Pass, false, 0)
		if len(next.Procs) != 1 || next.Procs[0].ID != long.id || next.Procs[0].Born != 0 || len(next.Procs[0].Hit) != 0 {
			t.Fatalf("living process: %+v", next.Procs)
		}
	}
}

func TestStickyWarnings(t *testing.T) {
	b := New("r", Begin{})
	p := b.Start("", "/x", "", nil)
	p.Stick("used io_uring")
	b.Warn("once")
	if w := b.Cut("a", record.Pass, false, 0).Warnings; len(w) != 2 {
		t.Fatal(w)
	}
	if w := b.Cut("b", record.Pass, false, 0).Warnings; len(w) != 1 || w[0] != "used io_uring" {
		t.Fatal(w)
	}
}
