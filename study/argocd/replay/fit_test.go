package main

import (
	"slices"
	"testing"

	"testreach/internal/objects"
	"testreach/internal/record"
	"testreach/internal/snap"
)

func program(sha string, functions ...string) *objects.Program {
	p := &objects.Program{SHA256: sha, Symbols: map[string][]objects.Symbol{}}
	for _, f := range functions {
		p.Symbols[f] = []objects.Symbol{{Name: f, Kind: objects.Func}}
	}
	return p
}

func version(programs map[string]*objects.Program) *snap.Snapshot {
	return &snap.Snapshot{Programs: programs}
}

func TestFit(t *testing.T) {
	old := version(map[string]*objects.Program{"m": program("1", "m.kept", "m.gone", "m.idle")})
	recorded := version(map[string]*objects.Program{"m": program("2", "m.kept", "m.idle", "m.later")})
	rec := &record.Record{Name: "T", Programs: map[string]record.Program{"p": {Main: "m", NoTrap: []string{"m.idle", "m.later"}}},
		Procs: []record.Proc{{Program: "p", Hit: []string{"m.kept", "m.later"}, Live: []string{"m.later"}, Lines: []string{"m.kept", "m.later"}}, {Exe: "/bin/git", Hit: nil}}}
	got := fit(unwatched([]*record.Record{rec}, old, recorded), old)[0]
	q := got.Procs[0]
	if !slices.Equal(q.Hit, []string{"m.kept"}) || len(q.Live) != 0 || !slices.Equal(q.Lines, []string{"m.kept"}) {
		t.Errorf("fitted %+v", q)
	}
	if want := []string{"m.idle", "m.gone"}; !slices.Equal(got.Programs["p"].NoTrap, want) {
		t.Errorf("unwatched %v, want %v", got.Programs["p"].NoTrap, want)
	}
	if got := fit([]*record.Record{rec}, old)[0].Programs["p"].NoTrap; !slices.Equal(got, []string{"m.idle"}) {
		t.Errorf("unwatched %v, want only the one that the recorder could not watch either", got)
	}
	asIs := unwatched([]*record.Record{rec}, old, recorded)[0]
	if want := []string{"m.idle", "m.later", "m.gone"}; !slices.Equal(asIs.Programs["p"].NoTrap, want) || len(asIs.Procs[0].Hit) != 2 {
		t.Errorf("as it is %v and %v, want the functions that only the older version has on top", asIs.Programs["p"].NoTrap, asIs.Procs[0].Hit)
	}
	if len(rec.Procs[0].Hit) != 2 || len(rec.Programs["p"].NoTrap) != 2 {
		t.Errorf("the recording itself was changed: %+v", rec)
	}
}

func TestCaches(t *testing.T) {
	base := version(map[string]*objects.Program{"m": program("1"), "e2e.test": program("2")})
	for name, c := range map[string]struct {
		now        *snap.Snapshot
		gos, whole bool
	}{
		"nothing":     {version(map[string]*objects.Program{"m": program("1"), "e2e.test": program("2")}), true, true},
		"the server":  {version(map[string]*objects.Program{"m": program("9"), "e2e.test": program("2")}), true, false},
		"the tests":   {version(map[string]*objects.Program{"m": program("1"), "e2e.test": program("9")}), false, false},
		"one more":    {version(map[string]*objects.Program{"m": program("1"), "e2e.test": program("2"), "n": program("3")}), true, false},
		"one is gone": {version(map[string]*objects.Program{"m": program("1")}), false, false},
	} {
		if gos, whole := caches(base, c.now, "e2e.test"); gos != c.gos || whole != c.whole {
			t.Errorf("%s changed: Go's cache %v, a whole cache %v", name, gos, whole)
		}
	}
	empty := version(map[string]*objects.Program{"m": program(""), "e2e.test": program("")})
	if gos, whole := caches(empty, empty, "e2e.test"); gos || whole {
		t.Error("two programs without a hash count as the same")
	}
}
