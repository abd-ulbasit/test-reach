package gen

import (
	"go/ast"
	"slices"
	"strconv"
	"strings"

	"testreach/bench/internal/change"
)

// startOrder changes the order of start-up code, or removes a piece of it.
func startOrder(s *source) *change.Change {
	l := s.anyPackage()
	if l == nil {
		return nil
	}
	ways := []func(*source, *checked) *change.Change{renamedFile, swappedDecls, newImport, newImport, goneInit}
	return ways[s.rng.IntN(len(ways))](s, l)
}

// renamedFile moves a file with start-up code to the front or the back of its package.
func renamedFile(s *source, l *checked) *change.Change {
	var with []int
	for i, file := range l.files {
		if slices.ContainsFunc(file.Decls, isStartDecl) {
			with = append(with, i)
		}
	}
	i, ok := pick(s, with, nil, 0)
	if !ok || len(with) < 2 {
		return nil
	}
	prefix := []string{"aa_", "zz_"}[s.rng.IntN(2)]
	dir := s.rel(l.p.Dir)
	return &change.Change{Sub: "renamed file", Where: dir + "/" + l.names[i], Desc: "renamed to " + prefix + l.names[i],
		Edits: []change.Edit{{Op: change.Rename, Path: dir + "/" + l.names[i], To: dir + "/" + prefix + l.names[i]}}}
}

func swappedDecls(s *source, l *checked) *change.Change {
	var spans []span
	for i, file := range l.files {
		var last ast.Decl
		for _, d := range file.Decls {
			if !isStartDecl(d) {
				continue
			}
			if last != nil {
				x := span{file: i, from: last.Pos(), to: d.End(), what: "swapped two declarations"}
				first := s.code(l, span{file: i, from: last.Pos(), to: last.End()})
				between := s.code(l, span{file: i, from: last.End(), to: d.Pos()})
				x.new = s.code(l, span{file: i, from: d.Pos(), to: d.End()}) + between + first
				spans = append(spans, x)
			}
			last = d
		}
	}
	x, ok := pick(s, spans, nil, 0)
	if !ok {
		return nil
	}
	return s.replace(l, x)
}

// newImport makes one package start before this one.
func newImport(s *source, l *checked) *change.Change {
	var other []*pkg
	for _, q := range slices.Concat(s.main, s.libs) {
		cycle := q.ImportPath == l.p.ImportPath || slices.Contains(q.Deps, l.p.ImportPath)
		if !cycle && q.Name != "main" && !strings.Contains(q.ImportPath, "/internal") || !cycle && q.Name != "main" && sameModule(q, l.p) {
			other = append(other, q)
		}
	}
	q, ok := pick(s, other, nil, 0)
	if !ok {
		return nil
	}
	decl := "import _ " + strconv.Quote(q.ImportPath)
	c := s.newFile(l, "zz_new.go", decl, "new import", decl)
	return c
}

func sameModule(a, b *pkg) bool {
	return a.Module != nil && b.Module != nil && a.Module.Main && b.Module.Main
}

// goneInit renames an init(), so that it no longer runs.
func goneInit(s *source, l *checked) *change.Change {
	var spans []span
	for i, file := range l.files {
		for _, d := range file.Decls {
			if fd, ok := d.(*ast.FuncDecl); ok && isStartDecl(d) {
				spans = append(spans, span{file: i, from: fd.Name.Pos(), to: fd.Name.End(), new: "zzNotInit", what: "init() no longer runs"})
			}
		}
	}
	x, ok := pick(s, spans, nil, 0)
	if !ok {
		return nil
	}
	return s.replace(l, x)
}
