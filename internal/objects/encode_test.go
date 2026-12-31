package objects

import (
	"slices"
	"testing"
)

// Each dep is listed once, so the stream itself must say which one every pointer means.
func TestMovedPointerToAKnownDepShows(t *testing.T) {
	a, b := dep{Pkg: "x", Idx: 1}, dep{Pkg: "x", Idx: 2}
	fingerprint := func(deps ...dep) rec {
		var s stream
		for _, d := range deps {
			s.str("dep")
			s.dep(d)
		}
		return s.rec()
	}
	one, two := fingerprint(a, b, a), fingerprint(a, b, b)
	if !slices.Equal(one.Deps, []dep{a, b}) || !slices.Equal(two.Deps, []dep{a, b}) {
		t.Fatalf("deps are %v and %v, want each once", one.Deps, two.Deps)
	}
	if one.Sum == two.Sum {
		t.Error("the third pointer moved from one dep to the other, and the fingerprint is the same")
	}
	// The same one level down: what is taken over from other fingerprints.
	outer := func(inner ...rec) rec {
		var s stream
		for _, c := range inner {
			s.str(string(c.Sum[:]))
			s.take(c)
		}
		return s.rec()
	}
	x, y := fingerprint(a), fingerprint(b)
	if x.Sum != y.Sum {
		t.Fatal("the fingerprints of single deps should differ in Deps only")
	}
	if three, four := outer(x, y, x), outer(x, y, y); three.Sum == four.Sum && slices.Equal(three.Deps, four.Deps) {
		t.Error("the third taken fingerprint has another dep, and nothing shows it")
	}
}

// A chain of types, each pointing twice at the one below, must not double the names every time.
func TestRefsDoNotMultiply(t *testing.T) {
	var c rec
	for level := range 40 {
		var s stream
		s.take(c)
		s.take(c)
		s.ref(rawRef{Name: string(rune('a' + level))})
		c = s.rec()
	}
	if len(c.Refs) != 40 {
		t.Errorf("%d names, want 40", len(c.Refs))
	}
}
