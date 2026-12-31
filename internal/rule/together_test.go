package rule

import (
	"slices"
	"strings"
	"testing"
)

// answers gives "TestA run", "TestB skip" and so on, and the rows behind each run.
func answers(p *Plan) (out []string, rows map[string][]Row) {
	rows = map[string][]Row{}
	for _, t := range p.Tests {
		word := " skip"
		if t.Run {
			word = " run"
		}
		out = append(out, t.Test+word)
		for _, r := range t.Reasons {
			rows[t.Test] = append(rows[t.Test], r.Row)
		}
	}
	return out, rows
}

// TestSharedServers: what one test leaves behind in a shared server reaches the others, whether
// it runs or is skipped. So without a word in the settings, all run or none.
func TestSharedServers(t *testing.T) {
	const claim = "every test starts its own server"
	change := func(w *world) { w.replace(fn("shop.handle", "2", "shop.prices")) }
	for _, c := range []struct {
		name     string
		isolated string
		tests    []string // that exist now; TestA has a recording, the others do not
		edit     func(w *world)
		want     string
		shared   []string // those that run for the others only
	}{
		{"nothing changed", "", []string{"TestA"}, func(w *world) {}, "TestA skip", nil},
		{"one runs, so the one before it runs too", "", []string{"TestA", "TestB"}, func(w *world) {}, "TestA run, TestB run", []string{"TestA"}},
		{"one runs, so the one after it runs too", "", []string{"Test0", "TestA"}, func(w *world) {}, "Test0 run, TestA run", []string{"TestA"}},
		{"all run for reasons of their own", "", []string{"TestA", "TestB"}, change, "TestA run, TestB run", nil},
		{"isolated tests are asked one by one", claim, []string{"TestA", "TestB"}, func(w *world) {}, "TestA skip, TestB run", nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld()
			w.cfg.Isolated = c.isolated
			w.in.Tests = c.tests
			c.edit(w)
			p := w.decide(t)
			got, rows := answers(p)
			if strings.Join(got, ", ") != c.want {
				t.Fatalf("got %v, want %s", got, c.want)
			}
			for name, list := range rows {
				if has := slices.Contains(list, RowShared); has != slices.Contains(c.shared, name) {
					t.Errorf("%s runs because of %v, runs for the others only: want %v", name, list, c.shared)
				}
			}
			noted := slices.ContainsFunc(p.Accounted, func(d Difference) bool { return d.Row == RowShared && d.Tests == len(c.shared) })
			if noted != (len(c.shared) > 0) {
				t.Errorf("accounted: %+v, want %d tests that run for the others", p.Accounted, len(c.shared))
			}
		})
	}
}

// TestSharedServersNamed: a person must be able to see which test pulls the others in.
func TestSharedServersNamed(t *testing.T) {
	w := newWorld()
	w.cfg.Isolated = ""
	w.in.Tests = []string{"TestA", "TestC", "TestB"}
	for _, d := range w.decide(t).Tests {
		if d.Test == "TestA" && (len(d.Reasons) != 1 || !strings.Contains(d.Reasons[0].What, "TestB")) {
			t.Fatalf("TestA runs because of %v, want TestB named, the first by name that runs", d.Reasons)
		}
	}
}

// TestSharedServersSwitchedOff: the benchmark switches one row off to show that it matters.
func TestSharedServersSwitchedOff(t *testing.T) {
	w := newWorld()
	w.cfg.Isolated = ""
	w.in.Tests, w.in.Without = []string{"TestA", "TestB"}, RowShared
	if got, _ := answers(w.decide(t)); strings.Join(got, ", ") != "TestA skip, TestB run" {
		t.Fatalf("got %v, want TestA skipped without this row", got)
	}
}

// TestIgnoredPrograms: the recorder was told to leave out a folder that holds a program under
// test. A test may have read that program as a file, and nobody would know.
func TestIgnoredPrograms(t *testing.T) {
	change := func(w *world) { w.replace(fn("shop.never", "2")) }
	for _, c := range []struct {
		name, folder string
		edit         func(w *world)
		run          bool
	}{
		{"the program changed", "/bin", change, true},
		{"the program is the same", "/bin", func(w *world) {}, false},
		{"another folder", "/var/log", change, false},
		{"a folder whose name begins the same", "/bi", change, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld()
			w.cfg.Outside = "one image"
			w.recs[1].Ignored = []string{c.folder}
			c.edit(w)
			if got := w.decide(t).Tests[0]; got.Run != c.run {
				t.Fatalf("run is %v because of %v, want %v", got.Run, got.Reasons, c.run)
			}
		})
	}
}
