package gen

import (
	"go/ast"
	"go/token"
	"go/types"
	"regexp"
	"slices"

	"testreach/bench/internal/change"
)

// declared is one package variable or constant with its value.
type declared struct {
	file  int
	name  string
	value ast.Expr
	of    types.Type
}

func (s *source) declarations(l *checked, tok token.Token) (all, used []declared) {
	uses := s.used(l)
	for i, file := range l.files {
		for _, d := range file.Decls {
			g, ok := d.(*ast.GenDecl)
			if !ok || g.Tok != tok {
				continue
			}
			for _, spec := range g.Specs {
				v := spec.(*ast.ValueSpec)
				if len(v.Names) != len(v.Values) {
					continue
				}
				for k, name := range v.Names {
					o := l.info.Defs[name]
					if o == nil || name.Name == "_" {
						continue
					}
					x := declared{i, name.Name, v.Values[k], o.Type()}
					all = append(all, x)
					if uses[o] {
						used = append(used, x)
					}
				}
			}
		}
	}
	return all, used
}

func changedVar(s *source) *change.Change   { return changedValue(s, token.VAR) }
func changedConst(s *source) *change.Change { return changedValue(s, token.CONST) }

func changedValue(s *source, tok token.Token) *change.Change {
	l := s.anyPackage()
	if l == nil {
		return nil
	}
	all, used := s.declarations(l, tok)
	d, ok := pick(s, all, used, 80)
	if !ok {
		return nil
	}
	spans := literals(d.value)
	if tok == token.VAR {
		spans = append(spans, fewerElements(d.value)...)
	}
	x, ok := pick(s, spans, nil, 0)
	if !ok {
		return nil
	}
	x.file = d.file
	c := s.replace(l, x)
	if c != nil {
		c.Desc = d.name + ": " + c.Desc
	}
	return c
}

// fewerElements removes one element of a composite value.
func fewerElements(node ast.Node) (out []span) {
	ast.Inspect(node, func(n ast.Node) bool {
		c, ok := n.(*ast.CompositeLit)
		if !ok {
			return true
		}
		for i, e := range c.Elts {
			x := span{from: e.Pos(), to: e.End(), what: "removed element"}
			if i+1 < len(c.Elts) {
				x.to = c.Elts[i+1].Pos()
			} else if i > 0 {
				x.from = c.Elts[i-1].End()
			}
			out = append(out, x)
		}
		return true
	})
	return out
}

// pair is two package variables of one package and one type, in the order they stand.
type pair struct {
	l    *checked
	a, b declared
}

// pairs lists every possible swap once, and those of which recorded tests use both.
func (s *source) pairs() (all, used []pair) {
	for _, p := range slices.Concat(s.main, s.libs) {
		if s.cfg.OnlyUsed && s.hits(p) == 0 {
			continue // a swap there would not be picked, and checking it costs time
		}
		l := s.load(p)
		if l == nil {
			continue
		}
		vars, seen := s.declarations(l, token.VAR)
		isUsed := func(d declared) bool {
			return slices.ContainsFunc(seen, func(u declared) bool { return u.value == d.value })
		}
		for i, a := range vars {
			for _, b := range vars[i+1:] {
				if !types.Identical(a.of, b.of) {
					continue
				}
				all = append(all, pair{l, a, b})
				if isUsed(a) && isUsed(b) {
					used = append(used, pair{l, a, b})
				}
			}
		}
	}
	return all, used
}

// swap exchanges the values of two package variables of the same type.
func swap(s *source) *change.Change {
	if s.swaps == nil {
		all, used := s.pairs()
		s.swaps = &[2][]pair{all, used}
	}
	p, ok := pick(s, s.swaps[0], s.swaps[1], 90)
	if !ok {
		return nil
	}
	l, a, b := p.l, p.a, p.b
	at := span{file: a.file, from: a.value.Pos(), to: a.value.End()}
	bt := span{file: b.file, from: b.value.Pos(), to: b.value.End()}
	ta, tb := s.code(l, at), s.code(l, bt)
	if ta == tb {
		return nil
	}
	at.new, bt.new = tb, ta
	return s.both(l, at, bt, a.name+" = "+clip(ta)+"  <=>  "+b.name+" = "+clip(tb))
}

// both replaces two spans; the second lies after the first, or in a later file.
func (s *source) both(l *checked, a, b span, desc string) *change.Change {
	textA := l.text[a.file]
	textB := l.text[b.file]
	textB = textB[:s.offset(b.from)] + b.new + textB[s.offset(b.to):]
	if a.file == b.file {
		textA = textB
	}
	textA = textA[:s.offset(a.from)] + a.new + textA[s.offset(a.to):]
	over := map[string]string{l.names[a.file]: textA}
	if a.file != b.file {
		over[l.names[b.file]] = textB
	}
	if _, err := s.check(l.p, over); err != nil {
		return nil
	}
	dir := s.rel(l.p.Dir)
	edit := func(x span) change.Edit { // the later one comes first so that offsets still hold
		return change.Edit{Op: change.Sub, Path: dir + "/" + l.names[x.file], Off: s.offset(x.from), Old: s.code(l, x), New: x.new}
	}
	return &change.Change{Sub: "swap", Where: dir, Desc: desc, Edits: []change.Edit{edit(b), edit(a)}}
}

var tagName = regexp.MustCompile(`(json|yaml|toml):"([^",]*)`)

func structTag(s *source) *change.Change {
	l := s.anyPackage()
	if l == nil {
		return nil
	}
	var spans []span
	for i, file := range l.files {
		ast.Inspect(file, func(n ast.Node) bool {
			if f, ok := n.(*ast.Field); ok && f.Tag != nil {
				for _, m := range tagName.FindAllStringSubmatchIndex(f.Tag.Value, -1) {
					name := f.Tag.Value[m[4]:m[5]]
					renamed := name + "X"
					if name == "" || name == "-" {
						renamed = "zz"
					}
					spans = append(spans, span{file: i, from: f.Tag.Pos(), to: f.Tag.End(),
						new: f.Tag.Value[:m[4]] + renamed + f.Tag.Value[m[5]:], what: "tag name"})
				}
			}
			return true
		})
	}
	x, ok := pick(s, spans, nil, 0)
	if !ok {
		return nil
	}
	return s.replace(l, x)
}

// methods that standard code looks for by name.
var methods = [][2]string{
	{"String", `() string { return "zz" }`}, {"Error", `() string { return "zz" }`},
	{"MarshalJSON", "() ([]byte, error) { return []byte(`\"zz\"`), nil }"},
	{"UnmarshalJSON", "([]byte) error { return nil }"}, {"MarshalYAML", `() (any, error) { return "zz", nil }`},
	{"MarshalText", `() ([]byte, error) { return []byte("zz"), nil }`}, {"IsZero", "() bool { return true }"},
	{"Is", "(error) bool { return true }"}, {"Unwrap", "() error { return nil }"}, {"Len", "() int { return 0 }"},
	{"Insurance", "() int { return 1 }"}, {"Abort", `() string { return "zz" }`},
}

func newMethod(s *source) *change.Change {
	l := s.anyPackage()
	if l == nil {
		return nil
	}
	var all, used []*types.TypeName
	uses := s.used(l)
	for _, name := range l.types.Scope().Names() {
		t, ok := l.types.Scope().Lookup(name).(*types.TypeName)
		if !ok || t.IsAlias() {
			continue
		}
		named, ok := t.Type().(*types.Named)
		if !ok || named.TypeParams().Len() > 0 || types.IsInterface(named) {
			continue
		}
		all = append(all, t)
		if uses[t] {
			used = append(used, t)
		}
	}
	t, ok := pick(s, all, used, 60)
	if !ok {
		return nil
	}
	m, star := methods[s.rng.IntN(len(methods))], ""
	if s.rng.IntN(3) == 0 {
		star = "*"
	}
	decl := "func (zz " + star + t.Name() + ") " + m[0] + m[1]
	return s.newFile(l, "zz_new.go", decl, m[0], decl)
}
