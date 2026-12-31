package objects

// What Compare lists, exactly.

import (
	"slices"
	"strconv"
	"testing"
)

func TestCompareSymbols(t *testing.T) {
	base := Symbol{Key: "k", Kind: Data, Code: Hash{1}, Frame: Hash{2}, Line: Hash{3}, LineNV: Hash{4}}
	with := func(change func(*Symbol)) Symbol {
		s := base
		change(&s)
		return s
	}
	for name, c := range map[string]struct {
		new  Symbol
		want []Change
	}{
		"same":         {base, nil},
		"code":         {with(func(s *Symbol) { s.Code = Hash{9} }), []Change{{"k", "k", Data, Code}}},
		"kind":         {with(func(s *Symbol) { s.Kind = Type }), []Change{{"k", "k", Type, Code}}},
		"frame":        {with(func(s *Symbol) { s.Frame = Hash{9} }), []Change{{"k", "k", Data, Frame}}},
		"line":         {with(func(s *Symbol) { s.Line, s.LineNV = Hash{9}, Hash{9} }), []Change{{"k", "k", Data, Line}}},
		"line-version": {with(func(s *Symbol) { s.Line = Hash{9} }), []Change{{"k", "k", Data, LineVersion}}},
	} {
		if got := Compare(program(base), program(c.new)).Changed; !slices.Equal(got, c.want) {
			t.Errorf("%s: %v", name, got)
		}
	}
	if got := Compare(program(), program(base)).Changed; !slices.Equal(got, []Change{{"k", "k", Data, Added}}) {
		t.Errorf("added: %v", got)
	}
	if got := Compare(program(base), program()).Changed; !slices.Equal(got, []Change{{"k", "k", Data, Removed}}) {
		t.Errorf("removed: %v", got)
	}
}

// Which package provides a copy decides which one the linker picks.
func TestCompareProviders(t *testing.T) {
	a, b, c := Symbol{Key: "k", Pkg: "a"}, Symbol{Key: "k", Pkg: "b"}, Symbol{Key: "k", Pkg: "c"}
	if d := Compare(program(a, b), program(c, b)); len(d.Changed) == 0 {
		t.Errorf("one of two copies from another package: %v", d.Changed)
	}
}

func TestCompareSortsAll(t *testing.T) {
	old, new := &Program{LinkVars: map[string]string{}, Unexplained: map[string]Hash{}}, &Program{LinkVars: map[string]string{}, Unexplained: map[string]Hash{}}
	old.Symbols, new.Symbols = map[string][]Symbol{}, map[string][]Symbol{}
	var keys []string
	for i := range 10 {
		n := strconv.Itoa(i)
		keys = append(keys, "k"+n)
		old.Symbols["k"+n] = []Symbol{{Key: "k" + n}}
		old.LinkVars["k"+n], new.LinkVars["k"+n] = "1", "2"
		new.LinkVars["same"+n], old.LinkVars["same"+n] = "1", "1"
	}
	d := Compare(old, new)
	var changed []string
	for _, c := range d.Changed {
		changed = append(changed, c.Key)
	}
	if !slices.Equal(changed, keys) || !slices.Equal(d.LinkVars, keys) {
		t.Errorf("symbols %v, -X %v", changed, d.LinkVars)
	}
	old.LinkVars, new.LinkVars = map[string]string{"gone": ""}, map[string]string{"came": ""}
	if got := Compare(old, new).LinkVars; !slices.Equal(got, []string{"came", "gone"}) {
		t.Errorf("-X added and removed: %v", got)
	}
	old.Unexplained["zz"], old.Unresolved = Hash{1}, []string{"gone", "stays"}
	new.Unexplained["zz"], new.Unresolved = Hash{2}, []string{"came", "stays"}
	if got := Compare(old, new).Unexplained; !slices.Equal(got, []string{"unresolved: came", "unresolved: gone", "zz"}) {
		t.Errorf("unexplained: %v", got)
	}
}

func TestCompareFlags(t *testing.T) {
	base := func() *Program {
		return &Program{InitOrder: []string{"i"}, Modules: []string{"m"}, GoDebug: "d", GoVersion: "v"}
	}
	if d := Compare(base(), base()); d.InitOrder || d.GoDebug || d.GoVersion || d.Modules {
		t.Errorf("no difference: %+v", d)
	}
	for name, change := range map[string]func(*Program){
		"order":   func(p *Program) { p.InitOrder = []string{"j"} },
		"godebug": func(p *Program) { p.GoDebug = "e" },
		"version": func(p *Program) { p.GoVersion = "w" },
		"modules": func(p *Program) { p.Modules = nil },
	} {
		p := base()
		change(p)
		d := Compare(base(), p)
		got := map[string]bool{"order": d.InitOrder, "godebug": d.GoDebug, "version": d.GoVersion, "modules": d.Modules}
		for flag, is := range got {
			if is != (flag == name) {
				t.Errorf("%s changed: %+v", name, d)
			}
		}
	}
}
