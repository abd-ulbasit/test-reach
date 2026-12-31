package objects

import (
	"slices"
	"strconv"
	"testing"
)

func program(symbols ...Symbol) *Program {
	p := &Program{Symbols: map[string][]Symbol{}}
	for _, s := range symbols {
		s.Name = s.Key
		p.Symbols[s.Key] = append(p.Symbols[s.Key], s)
	}
	return p
}

func TestReach(t *testing.T) {
	p := program(
		Symbol{Key: "f", Kind: Func, Refs: []string{"table"}},
		Symbol{Key: "g", Kind: Func, Refs: []string{"duffzero"}},
		Symbol{Key: "h", Kind: Func},
		// Two variables that point at each other.
		Symbol{Key: "table", Kind: Data, Refs: []string{"loop"}},
		Symbol{Key: "loop", Kind: Data, Refs: []string{"table", "value"}},
		Symbol{Key: "value", Kind: Data},
		// A function entered in the middle: what it reaches, its users reach.
		Symbol{Key: "duffzero", Kind: Func, Refs: []string{"value"}},
	)
	got := p.Reach(map[string]bool{"value": true, "duffzero": true})
	for f, want := range map[string][]string{"f": {"value"}, "g": {"duffzero", "value"}, "h": nil, "duffzero": {"value"}} {
		if !slices.Equal(got[f], want) {
			t.Errorf("%s reaches %v, want %v", f, got[f], want)
		}
	}
}

// Every test runs alone, chosen by name, so a new test in the list is no input of the others. What
// the list points at still counts for those who point at it themselves.
func TestReachDoesNotGoThroughTheListOfTests(t *testing.T) {
	p := program(
		Symbol{Key: "main.main", Kind: Func, Refs: []string{"main.tests<0>"}},
		Symbol{Key: "main.tests<0>", Kind: TestList, Refs: []string{"go:string.\"TestNew\"", "TestNew·f"}},
		Symbol{Key: "says", Kind: Func, Refs: []string{"go:string.\"TestNew\""}},
		Symbol{Key: "go:string.\"TestNew\"", Kind: Data},
		Symbol{Key: "TestNew·f", Kind: Data},
	)
	got := p.Reach(map[string]bool{"go:string.\"TestNew\"": true, "TestNew·f": true})
	if len(got["main.main"]) != 0 || !slices.Equal(got["says"], []string{"go:string.\"TestNew\""}) {
		t.Errorf("reach: %v", got)
	}
}

func TestReachKeepsTheSmallestFew(t *testing.T) {
	changed := map[string]bool{}
	symbols := []Symbol{{Key: "f", Kind: Func, Refs: []string{"v0"}}}
	for i := range 9 {
		s := Symbol{Key: "v" + strconv.Itoa(i), Kind: Data, Refs: []string{"v" + strconv.Itoa(i+1)}}
		symbols, changed[s.Key] = append(symbols, s), true
	}
	want := []string{"v0", "v1", "v2", "v3", "v4"}
	for range 20 {
		if got := program(symbols...).Reach(changed)["f"]; !slices.Equal(got, want) {
			t.Fatalf("got %v", got)
		}
	}
}

func TestCallers(t *testing.T) {
	p := program(
		Symbol{Key: "asked", Kind: Func},
		Symbol{Key: "direct", Kind: Func, Calls: []string{"asked"}},
		Symbol{Key: "throughData", Kind: Func, Refs: []string{"hook"}},
		Symbol{Key: "hook", Kind: Data, Calls: []string{"asked"}},
		Symbol{Key: "other", Kind: Func},
	)
	if got := p.Callers("asked"); !slices.Equal(got, []string{"direct", "throughData"}) {
		t.Errorf("callers: %v", got)
	}
	for name, extra := range map[string]Symbol{
		"data nobody points at": {Key: "lonely", Kind: Data, Calls: []string{"asked"}},
		"a method table":        {Key: "type:T", Kind: Type, Calls: []string{"asked"}},
	} {
		p.Symbols[extra.Key] = []Symbol{extra}
		if got := p.Callers("asked"); !slices.Contains(got, Unknown) {
			t.Errorf("%s: callers %v, want %s among them", name, got, Unknown)
		}
		delete(p.Symbols, extra.Key)
	}
}

func TestReachLookups(t *testing.T) {
	p := program(
		Symbol{Key: "main.v<0>", Kind: Data},
		Symbol{Key: "a.com/x%2ey.v<0>", Kind: Data},
		Symbol{Key: "main.f", Kind: Func},
	)
	for name, want := range map[string]string{"main.v": "main.v<0>", "a.com/x.y.v": "a.com/x%2ey.v<0>"} {
		if key, ok := p.VarKey(name); !ok || key != want {
			t.Errorf("VarKey(%s) = %q %v", name, key, ok)
		}
	}
	for _, name := range []string{"main.f", "main.none", "v"} {
		if key, ok := p.VarKey(name); ok || key != "" {
			t.Errorf("VarKey(%s) = %q %v", name, key, ok)
		}
	}
	if !p.Has("main.f") || p.Has("main.none") || p.Has("main.v<0>") {
		t.Error("Has")
	}
	for i := range 8 {
		p.Symbols["w"+strconv.Itoa(i)] = []Symbol{{Key: "w" + strconv.Itoa(i), Name: "main.f", Kind: Func}}
	}
	p.index = nil
	if got := p.KeysNamed("main.f.abi0"); len(got) != 9 || !slices.IsSorted(got) {
		t.Errorf("keys of main.f: %v", got)
	}
}

// Two functions of one name, such as a wrapper for another ABI, are answered together.
func TestReachMergesOneName(t *testing.T) {
	changed := map[string]bool{}
	symbols := []Symbol{}
	for i := range 7 {
		v := "v" + strconv.Itoa(i)
		symbols, changed[v] = append(symbols, Symbol{Key: v, Kind: Data}), true
	}
	p := program(symbols...)
	p.Symbols["f<0>"] = []Symbol{{Key: "f<0>", Name: "f", Kind: Func, Refs: []string{"v6", "v4", "v2", "v1"}}}
	p.Symbols["f<1>"] = []Symbol{{Key: "f<1>", Name: "f", Kind: Func, Refs: []string{"v5", "v3", "v2", "v0"}}}
	for range 20 {
		if got := p.Reach(changed)["f"]; !slices.Equal(got, []string{"v0", "v1", "v2", "v3", "v4"}) {
			t.Fatalf("got %v", got)
		}
	}
}

func TestCallersThroughChains(t *testing.T) {
	for name, c := range map[string]struct {
		symbols []Symbol
		want    []string
	}{
		"a func is where it ends":           {[]Symbol{{Key: "f", Kind: Func, Calls: []string{"asked"}}, {Key: "g", Kind: Func, Refs: []string{"f"}}}, []string{"f"}},
		"data in a circle":                  {[]Symbol{{Key: "one", Kind: Data, Calls: []string{"asked"}, Refs: []string{"two"}}, {Key: "two", Kind: Data, Refs: []string{"one"}}}, []string{Unknown}},
		"a method table that a func uses":   {[]Symbol{{Key: "type:T", Kind: Type, Calls: []string{"asked"}}, {Key: "f", Kind: Func, Refs: []string{"type:T"}}}, []string{Unknown, "f"}},
		"a lost mention beside a found one": {[]Symbol{{Key: "hook", Kind: Data, Calls: []string{"asked"}}, {Key: "f", Kind: Func, Refs: []string{"hook"}}, {Key: "lonely", Kind: Data, Refs: []string{}}, {Key: "data", Kind: Data, Refs: []string{"hook"}}}, []string{Unknown, "f"}},
	} {
		p := program(append(c.symbols, Symbol{Key: "asked", Kind: Func})...)
		if got := p.Callers("asked"); !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
	if got := program(Symbol{Key: "f", Kind: Func}).Callers("none"); got != nil {
		t.Errorf("callers of nothing: %v", got)
	}
}

func TestCompareVariants(t *testing.T) {
	a := Symbol{Key: "k", Kind: Data, Pkg: "a", Code: Hash{1}}
	b := Symbol{Key: "k", Kind: Data, Pkg: "b", Code: Hash{2}}
	swapped := []Symbol{{Key: "k", Kind: Data, Pkg: "a", Code: Hash{2}}, {Key: "k", Kind: Data, Pkg: "b", Code: Hash{1}}}
	for name, c := range map[string]struct {
		old, new []Symbol
		changed  bool
	}{
		"same":                        {[]Symbol{a, b}, []Symbol{a, b}, false},
		"one copy gone":               {[]Symbol{a, b}, []Symbol{a}, true},
		"copies traded places":        {[]Symbol{a, b}, swapped, true},
		"same content, other package": {[]Symbol{a}, []Symbol{{Key: "k", Kind: Data, Pkg: "b", Code: Hash{1}}}, false},
	} {
		d := Compare(program(c.old...), program(c.new...))
		if (len(d.Changed) > 0) != c.changed {
			t.Errorf("%s: %v", name, d.Changed)
		}
	}
}
