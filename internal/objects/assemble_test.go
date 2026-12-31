package objects

// Assembly on tables made by hand: each rule on its own, without a compiler.

import (
	"slices"
	"testing"
)

func record(sum byte, refs ...string) rec {
	r := rec{Sum: Hash{sum}}
	for _, name := range refs {
		r.Refs = append(r.Refs, rawRef{Name: name})
	}
	return r
}

func TestAssembleResolve(t *testing.T) {
	a := &assembler{memo: map[dep]*resolved{}, tables: map[string]*table{"q": {Defs: []def{
		{Name: "n"},
		{Content: rec{Sum: Hash{1}, Deps: []dep{{Pkg: "q", Idx: 0}}}},
		{Content: rec{Sum: Hash{2}, Deps: []dep{{Pkg: "q", Idx: 2}}}},
		{Content: rec{Sum: Hash{3}, Deps: []dep{{Pkg: "nowhere"}}}},
	}}}}
	for range 2 {
		named, err := a.resolve(dep{Pkg: "q", Idx: 0})
		if err != nil || named.id != "n" || len(named.refs) != 1 || named.refs[0].Name != "n" {
			t.Fatalf("a named symbol: %+v %v", named, err)
		}
		content, err := a.resolve(dep{Pkg: "q", Idx: 1})
		if err != nil || content.id[0] != '=' || len(content.refs) != 1 {
			t.Fatalf("an unnamed symbol: %+v %v", content, err)
		}
	}
	if r, err := a.resolve(dep{Pkg: "q", Idx: 2}); err != nil || r.id[0] != '=' {
		t.Errorf("data that points at itself: %+v %v", r, err)
	}
	for name, d := range map[string]dep{"no package": {Pkg: "z"}, "past the end": {Pkg: "q", Idx: 4}, "bad inside": {Pkg: "q", Idx: 3}} {
		if r, err := a.resolve(d); err == nil {
			t.Errorf("%s: %+v", name, r)
		}
	}
}

func TestAssembleFinish(t *testing.T) {
	a := &assembler{memo: map[dep]*resolved{}, tables: map[string]*table{"q": {Defs: []def{{Name: "b"}, {Name: "c"}}}}}
	plain := record(1, "z")
	if sum, refs, err := a.finish(plain); err != nil || sum != plain.Sum || !slices.Equal(refs, plain.Refs) {
		t.Errorf("without deps: %v %v %v", sum, refs, err)
	}
	with := func(idx uint32, mid bool) (Hash, []rawRef) {
		c := record(1, "z", "b")
		c.Deps = []dep{{Pkg: "q", Idx: idx, Mid: mid}}
		sum, refs, err := a.finish(c)
		if err != nil {
			t.Fatal(err)
		}
		return sum, refs
	}
	b, refs := with(0, false)
	if c, _ := with(1, false); b == c || b == plain.Sum {
		t.Error("the fingerprint does not say which dep")
	}
	if !slices.Equal(refs, []rawRef{{Name: "b"}, {Name: "z"}}) {
		t.Errorf("names once and sorted: %v", refs)
	}
	if _, refs = with(1, true); !slices.Contains(refs, rawRef{Name: "c", Mid: true}) {
		t.Errorf("a pointer into the middle: %v", refs)
	}
	a.tables["q"].Defs[1] = def{Content: rec{Sum: Hash{9}, Refs: []rawRef{{Name: "m", Mid: true}}}}
	a.memo = map[dep]*resolved{}
	if _, refs = with(1, false); !slices.Contains(refs, rawRef{Name: "m", Mid: true}) {
		t.Errorf("a name already marked stays marked: %v", refs)
	}
	bad := rec{Deps: []dep{{Pkg: "nowhere"}}}
	if _, _, err := a.finish(bad); err == nil {
		t.Error("an unknown dep was taken")
	}
}

func assembled(t *testing.T, kept []string, tables map[string]*table) *Program {
	t.Helper()
	p, names := &Program{}, map[string]bool{}
	for _, name := range kept {
		names[name] = true
	}
	pkgs := []string{"a", "b"}
	for _, pkg := range pkgs {
		if tables[pkg] == nil {
			tables[pkg] = &table{}
		}
	}
	if err := assemble(p, pkgs, tables, names, false); err != nil {
		t.Fatal(err)
	}
	return p
}

func sym(name string, typ uint8, code rec) rawSym {
	return rawSym{Key: name, Name: name, Type: typ, Code: code}
}

func TestAssembleKeptAndUnexplained(t *testing.T) {
	f := rawSym{Key: "f", Name: "f", Type: kinds.text, Str: "s", Code: record(1, "c"), Frame: record(2, "r"), Line: record(3, "l"), NoV: record(4, "v")}
	data := func(name string) rawSym { return sym(name, 0, record(5)) }
	tables := func(foreignSum byte) map[string]*table {
		return map[string]*table{"a": {Syms: []rawSym{f, data("c"), data("r"), data("l"), data("v"), data("dropped")}, Foreign: []foreign{{Name: "x.o", Sum: Hash{foreignSum}}}}}
	}
	kept := []string{"f", "c", "r", "l", "v", "gone", "x..stmp_1"}
	p := assembled(t, kept, tables(1))
	s := p.Symbols["f"][0]
	if s.Code == (Hash{}) || s.Frame == (Hash{}) || s.Line == (Hash{}) || s.LineNV == (Hash{}) || s.Str != "s" || s.Pkg != "a" {
		t.Errorf("fingerprints of f: %+v", s)
	}
	if !slices.Equal(s.Refs, []string{"c", "r"}) {
		t.Errorf("only code and frame point at things: %v", s.Refs)
	}
	if p.Symbols["dropped"] != nil || !slices.Equal(p.Unresolved, []string{"gone"}) {
		t.Errorf("dropped %v, unresolved %v", p.Symbols["dropped"], p.Unresolved)
	}
	if len(p.Unexplained) != 1 || p.Unexplained["a"] == assembled(t, kept, tables(2)).Unexplained["a"] {
		t.Errorf("unexplained bytes: %v", p.Unexplained)
	}
}

// Copies of one name that differ stay apart, each with its own names. Equal copies are one.
func TestAssembleVariants(t *testing.T) {
	toX, toY := sym("d", 0, record(1, "x")), sym("d", 0, record(2, "y"))
	p := assembled(t, []string{"d", "x", "y"}, map[string]*table{
		"a": {Syms: []rawSym{toX, sym("x", 0, record(3)), sym("y", 0, record(4))}},
		"b": {Syms: []rawSym{toY, toX}},
	})
	d := p.Symbols["d"]
	if len(d) != 2 || !slices.Equal(d[0].Refs, []string{"x"}) || !slices.Equal(d[1].Refs, []string{"y"}) {
		t.Errorf("variants: %+v", d)
	}
}

func TestAssembleRefsAndCalls(t *testing.T) {
	user := sym("u", kinds.text, rec{Sum: Hash{1}, Refs: []rawRef{
		{Name: "z"}, {Name: "a"}, {Name: "z"}, {Name: "g"}, {Name: "h", Mid: true}, {Name: "f"}, {Name: "f"},
		{Name: "same"}, {Name: "static:s", Key: true},
	}})
	wrapper := sym("same", kinds.text, record(1, "same"))
	wrapper.Key = "same<0>"
	static := sym("s", 0, record(1))
	static.Key = "static:s"
	self := sym("same", kinds.text, record(2))
	self.Key = "same<1>"
	p := assembled(t, []string{"u", "a", "z", "f", "g", "h", "same", "s"}, map[string]*table{"a": {Syms: []rawSym{
		user, sym("a", 0, record(1)), sym("z", 0, record(1)), sym("f", kinds.text, record(1)), sym("g", kinds.text, record(1)),
		sym("h", kinds.text, record(1)), wrapper, self, static,
	}}})
	u := p.Symbols["u"][0]
	if !slices.Equal(u.Refs, []string{"a", "h", "static:s", "z"}) {
		t.Errorf("refs %v", u.Refs)
	}
	if !slices.Equal(u.Calls, []string{"f", "g", "h", "same<0>", "same<1>"}) {
		t.Errorf("calls %v", u.Calls)
	}
	if w := p.Symbols["same<0>"][0]; len(w.Calls) != 0 {
		t.Errorf("a wrapper does not call its own name: %v", w.Calls)
	}
}

func TestAssembleKinds(t *testing.T) {
	for _, c := range []struct {
		name, pkg string
		typ       uint8
		test      bool
		want      Kind
	}{
		{"f", "p", kinds.text, false, Func},
		{"p..inittask", "p", 0, false, InitTask},
		{"type:T", "p", 0, false, Type},
		{"go:itab.T,I", "p", 0, false, Type},
		{"main.tests", "main", 0, true, TestList},
		{"main.benchmarks", "main", 0, true, TestList},
		{"main.fuzzTargets", "main", 0, true, TestList},
		{"main.examples", "main", 0, true, TestList},
		{"main.tests", "main", 0, false, Data},
		{"main.tests", "p", 0, true, Data},
		{"main.other", "main", 0, true, Data},
	} {
		if got := kindOf(c.test, c.pkg, &rawSym{Name: c.name, Type: c.typ}); got != c.want {
			t.Errorf("%+v: %v", c, got)
		}
	}
}
