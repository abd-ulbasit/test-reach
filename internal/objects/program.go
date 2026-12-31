package objects

// Assembles one program from the tables of its archives and the linker's list of kept names.

import (
	"cmp"
	"crypto/sha256"
	"fmt"
	"slices"
	"strings"
)

type assembler struct {
	tables map[string]*table
	strs   map[string]string
	memo   map[dep]*resolved
}

type resolved struct {
	id   string
	refs []rawRef
}

func (a *assembler) intern(s string) string {
	if v, ok := a.strs[s]; ok {
		return v
	}
	s = strings.Clone(s)
	a.strs[s] = s
	return s
}

// resolve names a symbol that an object pointed at by number. A number we cannot turn into a
// name or a content is an error: an unknown must never look like another unknown.
func (a *assembler) resolve(d dep) (*resolved, error) {
	key := dep{Pkg: d.Pkg, Idx: d.Idx}
	if r, ok := a.memo[key]; ok {
		if r == nil {
			return &resolved{id: "cycle"}, nil
		}
		return r, nil
	}
	t := a.tables[d.Pkg]
	if t == nil || int(d.Idx) >= len(t.Defs) {
		return nil, fmt.Errorf("symbol %d of package %q: no such symbol in the archives of this program", d.Idx, d.Pkg)
	}
	def := &t.Defs[d.Idx]
	if def.Name != "" {
		r := &resolved{id: def.Name, refs: []rawRef{{Name: def.Name}}}
		a.memo[key] = r
		return r, nil
	}
	a.memo[key] = nil
	sum, refs, err := a.finish(def.Content)
	if err != nil {
		return nil, err
	}
	r := &resolved{id: "=" + string(sum[:]), refs: refs}
	a.memo[key] = r
	return r, nil
}

// finish fills the deps of a fingerprint in.
func (a *assembler) finish(c rec) (Hash, []rawRef, error) {
	if len(c.Deps) == 0 {
		return c.Sum, c.Refs, nil
	}
	b := slices.Clone(c.Sum[:])
	refs := slices.Clone(c.Refs)
	for _, d := range c.Deps {
		r, err := a.resolve(d)
		if err != nil {
			return Hash{}, nil, err
		}
		b = fmt.Appendf(b, "%d:%s", len(r.id), r.id)
		for _, ref := range r.refs {
			ref.Mid = ref.Mid || d.Mid
			refs = append(refs, ref)
		}
	}
	// Unnamed data can point at unnamed data many levels deep, and each level hands all its
	// names on. Without this they multiply.
	slices.SortFunc(refs, func(x, y rawRef) int {
		return cmp.Or(strings.Compare(x.Name, y.Name), cmp.Compare(bit(x.Key), bit(y.Key)), cmp.Compare(bit(x.Mid), bit(y.Mid)))
	})
	return sha256.Sum256(b), slices.Clip(slices.Compact(refs)), nil
}

func bit(b bool) int {
	if b {
		return 1
	}
	return 0
}

type wantRefs struct {
	sym  *Symbol
	refs []rawRef
}

// assemble builds the symbols of the kept names. pkgs lists the archives in a fixed order, so
// that the variants of a duplicated name always come in the same order.
func assemble(p *Program, pkgs []string, tables map[string]*table, kept map[string]bool, test bool) error {
	a := &assembler{tables: tables, strs: map[string]string{}, memo: map[dep]*resolved{}}
	p.Symbols = map[string][]Symbol{}
	p.Unexplained = map[string]Hash{}
	type variant struct {
		key                          string
		code, frame, line, noVersion Hash
	}
	seen := map[variant]int{}
	var todo []wantRefs
	found := map[string]bool{}
	for _, pkg := range pkgs {
		t := tables[pkg]
		if len(t.Foreign) > 0 {
			var b []byte
			for _, f := range t.Foreign {
				b = fmt.Appendf(b, "%d:%s%x", len(f.Name), f.Name, f.Sum)
			}
			p.Unexplained[pkg] = sha256.Sum256(b)
		}
		for i := range t.Syms {
			s := &t.Syms[i]
			if !kept[s.Name] {
				continue
			}
			found[s.Name] = true
			sym := Symbol{Key: a.intern(s.Key), Name: a.intern(s.Name), Pkg: a.intern(pkg), Kind: kindOf(test, pkg, s), Str: a.intern(s.Str)}
			var refs []rawRef
			for _, f := range []struct {
				from rec
				to   *Hash
			}{{s.Code, &sym.Code}, {s.Frame, &sym.Frame}, {s.Line, &sym.Line}, {s.NoV, &sym.LineNV}} {
				if f.from.Sum == (Hash{}) {
					continue
				}
				sum, r, err := a.finish(f.from)
				if err != nil {
					return fmt.Errorf("symbol %s of %s: %w", s.Name, pkg, err)
				}
				*f.to = sum
				if f.to == &sym.Code || f.to == &sym.Frame {
					refs = append(refs, r...)
				}
			}
			v := variant{sym.Key, sym.Code, sym.Frame, sym.Line, sym.LineNV}
			n, ok := seen[v]
			if !ok {
				n = len(p.Symbols[sym.Key])
				seen[v] = n
				p.Symbols[sym.Key] = append(p.Symbols[sym.Key], sym)
			}
			if len(refs) > 0 {
				todo = append(todo, wantRefs{&p.Symbols[sym.Key][n], refs})
			}
		}
	}
	a.link(p, todo)
	for name := range kept {
		// Kept inittasks are all in the linker's schedule unless dumpdep stopped telling us
		// the order.
		if strings.HasSuffix(name, "..inittask") && found[name] && !slices.Contains(p.InitOrder, name) {
			return fmt.Errorf("start-up record %s is kept but not in the linker's order", name)
		}
		if !found[name] && !numbered(name) {
			p.Unresolved = append(p.Unresolved, name)
		}
	}
	slices.Sort(p.Unresolved)
	return nil
}

// link turns referenced names into keys, once every key is known. Refs gets all data, and a
// function only when the pointer has an offset, because then it can be entered in the middle.
// Calls gets every function.
func (a *assembler) link(p *Program, todo []wantRefs) {
	byName := map[string][]string{}
	for key, l := range p.Symbols {
		byName[l[0].Name] = append(byName[l[0].Name], key)
	}
	// Two entries can stand for one Symbol, which may have moved when its list grew.
	type at struct {
		key string
		n   int
	}
	refs, calls := map[at][]string{}, map[at][]string{}
	for _, w := range todo {
		list := p.Symbols[w.sym.Key]
		where := at{w.sym.Key, slices.IndexFunc(list, func(s Symbol) bool {
			return s.Code == w.sym.Code && s.Frame == w.sym.Frame && s.Line == w.sym.Line && s.LineNV == w.sym.LineNV
		})}
		add := func(r rawRef) {
			keys := byName[r.Name]
			if r.Key {
				keys = []string{r.Name}
			}
			for _, k := range keys {
				l := p.Symbols[k]
				if len(l) == 0 || k == w.sym.Key {
					continue
				}
				if l[0].Kind == Func && l[0].Name != w.sym.Name {
					calls[where] = append(calls[where], l[0].Key)
				}
				if l[0].Kind != Func || r.Mid {
					refs[where] = append(refs[where], l[0].Key)
				}
			}
		}
		for _, r := range w.refs {
			add(r)
		}
	}
	for k, r := range refs {
		slices.Sort(r)
		p.Symbols[k.key][k.n].Refs = slices.Clip(slices.Compact(r))
	}
	for k, r := range calls {
		slices.Sort(r)
		p.Symbols[k.key][k.n].Calls = slices.Clip(slices.Compact(r))
	}
}

var testLists = map[string]bool{"main.tests": true, "main.benchmarks": true, "main.fuzzTargets": true, "main.examples": true}

// kindOf names the rule that applies. test says that the program was asked for as a test
// binary: only there are these variables of package main the generated lists.
func kindOf(test bool, pkg string, s *rawSym) Kind {
	switch {
	case s.Type == kinds.text || s.Type == kinds.textFIPS:
		return Func
	case strings.HasSuffix(s.Name, "..inittask"):
		return InitTask
	case strings.HasPrefix(s.Name, "type:") || strings.HasPrefix(s.Name, "go:itab."):
		return Type
	case test && pkg == "main" && testLists[s.Name]:
		return TestList
	}
	return Data
}
