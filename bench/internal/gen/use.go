package gen

import (
	"go/ast"
	"go/token"
	"go/types"
	"path/filepath"
	"strings"
)

// symbol is the name a package's symbols start with, as the linker writes it.
func symbol(p *pkg) string {
	if p.Name == "main" {
		return "main"
	}
	path := p.ImportPath
	i := strings.LastIndex(path, "/") + 1
	return path[:i] + strings.ReplaceAll(path[i:], ".", "%2e")
}

func (s *source) hits(p *pkg) int {
	prefix := symbol(p) + "."
	if n, ok := s.counts[prefix]; ok {
		return n
	}
	n := 0
	for f := range s.hit {
		if strings.HasPrefix(f, prefix) {
			n++
		}
	}
	s.counts[prefix] = n
	return n
}

// entered says whether a recorded test entered this declared function.
func (s *source) entered(l *checked, f *ast.FuncDecl) bool {
	name := symbol(l.p) + "."
	if f.Recv == nil {
		return s.hit[name+f.Name.Name] || s.hit[name+f.Name.Name+"[...]"]
	}
	t := f.Recv.List[0].Type
	if star, ok := t.(*ast.StarExpr); ok {
		t = star.X
	}
	if x, ok := t.(*ast.IndexExpr); ok {
		t = x.X
	}
	id, ok := t.(*ast.Ident)
	return ok && (s.hit[name+id.Name+"."+f.Name.Name] || s.hit[name+"(*"+id.Name+")."+f.Name.Name])
}

// used is every object named in a function that a recorded test entered.
func (s *source) used(l *checked) map[types.Object]bool {
	used := map[types.Object]bool{}
	for _, file := range l.files {
		for _, d := range file.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Body == nil || !s.entered(l, fd) {
				continue
			}
			ast.Inspect(fd, func(n ast.Node) bool {
				if id, ok := n.(*ast.Ident); ok && l.info.Uses[id] != nil {
					used[l.info.Uses[id]] = true
				}
				return true
			})
		}
	}
	return used
}

// pick takes one of all, preferring the used ones percent times in a hundred.
func pick[T any](s *source, all, used []T, percent int) (T, bool) {
	var zero T
	if s.cfg.OnlyUsed {
		percent = 100
	}
	if len(used) > 0 && s.rng.IntN(100) < percent {
		all = used
	}
	if len(all) == 0 {
		return zero, false
	}
	return all[s.rng.IntN(len(all))], true
}

func (s *source) offset(p token.Pos) int { return s.fset.Position(p).Offset }

func (s *source) rel(path string) string {
	r, err := filepath.Rel(s.cfg.Tree, path)
	if err != nil {
		return path
	}
	return filepath.ToSlash(r)
}

// clip shortens code for a description.
func clip(text string) string {
	text = strings.Join(strings.Fields(text), " ")
	if len(text) > 90 {
		text = text[:90] + "..."
	}
	return text
}
