package objects

import "strings"

// names keeps one copy of every string, across the tables of all archives.
type names map[string]string

func (n names) one(s string) string {
	if have, ok := n[s]; ok {
		return have
	}
	s = strings.Clone(s) // it may be a piece of a whole archive
	n[s] = s
	return s
}

// trim drops the symbols that the linker did not keep: assemble never looks at them. A program
// like Argo CD is linked from thousands of packages of which it uses a small part, and all their
// tables together do not fit into the memory of a CI machine.
func (t *table) trim(kept map[string]bool, one names) {
	var syms []rawSym
	for i := range t.Syms {
		s := &t.Syms[i]
		if !kept[s.Name] {
			continue
		}
		s.Key, s.Name, s.Str = one.one(s.Key), one.one(s.Name), one.one(s.Str)
		for _, r := range []*rec{&s.Code, &s.Frame, &s.Line, &s.NoV} {
			r.trim(one)
		}
		syms = append(syms, *s)
	}
	t.Syms = syms
	for i := range t.Defs {
		t.Defs[i].Name = one.one(t.Defs[i].Name)
		t.Defs[i].Content.trim(one)
	}
}

func (r *rec) trim(one names) {
	for i := range r.Refs {
		r.Refs[i].Name = one.one(r.Refs[i].Name)
	}
	for i := range r.Deps {
		r.Deps[i].Pkg = one.one(r.Deps[i].Pkg)
	}
}
