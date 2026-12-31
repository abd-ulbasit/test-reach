package objects

// Compare lists everything that differs between two builds of one program. Anything left out
// here is a change the rule never hears of.

import (
	"maps"
	"slices"
	"strings"
)

// How says in which way a symbol differs.
type How uint8

const (
	Added How = iota + 1
	Removed
	Code
	Frame
	Line        // line numbers or file names
	LineVersion // the same, only by the module version in file paths
)

func (h How) String() string {
	return [...]string{"?", "added", "removed", "code", "frame", "line", "line-version"}[min(int(h), 6)]
}

// Change is one way one symbol differs.
type Change struct {
	Key, Name string
	Kind      Kind
	How       How
}

// Diff is all that differs.
type Diff struct {
	Changed                                []Change // sorted by Key, then How
	InitOrder, GoDebug, GoVersion, Modules bool
	LinkVars                               []string // names of -X values
	// Unexplained lists packages whose bytes we cannot explain differ, and "unresolved: name"
	// for kept names without a definition that came or went.
	Unexplained []string
}

// column is one fingerprint of every variant of a key. With several variants the package that
// provides each counts too, because it can decide which one the linker picks.
func column(l []Symbol, f func(*Symbol) Hash) string {
	var b []byte
	for i := range l {
		if len(l) > 1 {
			b = append(append(b, l[i].Pkg...), 0)
		}
		h := f(&l[i])
		b = append(b, h[:]...)
	}
	return string(b)
}

func compareKey(key string, old, new []Symbol) []Change {
	s := new
	if len(s) == 0 {
		s = old
	}
	c := Change{Key: key, Name: s[0].Name, Kind: s[0].Kind}
	one := func(h How) []Change { c.How = h; return []Change{c} }
	switch {
	case len(old) == 0:
		return one(Added)
	case len(new) == 0:
		return one(Removed)
	}
	var out []Change
	differs := func(f func(*Symbol) Hash) bool { return column(old, f) != column(new, f) }
	add := func(h How) { out = append(out, one(h)...) }
	if old[0].Kind != new[0].Kind || differs(func(s *Symbol) Hash { return s.Code }) {
		add(Code)
	}
	if differs(func(s *Symbol) Hash { return s.Frame }) {
		add(Frame)
	}
	if differs(func(s *Symbol) Hash { return s.Line }) {
		if differs(func(s *Symbol) Hash { return s.LineNV }) {
			add(Line)
		} else {
			add(LineVersion)
		}
	}
	return out
}

// Compare gives the differences between two builds.
func Compare(old, new *Program) *Diff {
	d := &Diff{
		InitOrder: !slices.Equal(old.InitOrder, new.InitOrder),
		GoDebug:   old.GoDebug != new.GoDebug,
		GoVersion: old.GoVersion != new.GoVersion,
		Modules:   !slices.Equal(old.Modules, new.Modules),
	}
	keys := slices.Collect(maps.Keys(old.Symbols))
	for k := range new.Symbols {
		if _, ok := old.Symbols[k]; !ok {
			keys = append(keys, k)
		}
	}
	slices.Sort(keys)
	for _, k := range keys {
		d.Changed = append(d.Changed, compareKey(k, old.Symbols[k], new.Symbols[k])...)
	}
	for _, name := range oneSided(old.LinkVars, new.LinkVars) {
		d.LinkVars = append(d.LinkVars, name)
	}
	d.Unexplained = oneSided(old.Unexplained, new.Unexplained)
	for _, n := range oneSided(set(old.Unresolved), set(new.Unresolved)) {
		d.Unexplained = append(d.Unexplained, "unresolved: "+n)
	}
	slices.SortFunc(d.Unexplained, strings.Compare)
	return d
}

func set(l []string) map[string]bool {
	m := make(map[string]bool, len(l))
	for _, s := range l {
		m[s] = true
	}
	return m
}

// oneSided lists the keys that are on one side only or have two values.
func oneSided[V comparable](a, b map[string]V) []string {
	var out []string
	for k, v := range a {
		if w, ok := b[k]; !ok || v != w {
			out = append(out, k)
		}
	}
	for k := range b {
		if _, ok := a[k]; !ok {
			out = append(out, k)
		}
	}
	slices.Sort(out)
	return out
}
