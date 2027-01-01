package gen

import (
	"fmt"
	"go/ast"
	"go/token"
	"strconv"
	"strings"

	"testreach/bench/internal/change"
)

type function struct {
	file int
	decl *ast.FuncDecl
}

func (s *source) functions(l *checked) (all, used []function) {
	for i, file := range l.files {
		for _, d := range file.Decls {
			if fd, ok := d.(*ast.FuncDecl); ok && fd.Body != nil {
				all = append(all, function{i, fd})
				if s.entered(l, fd) {
					used = append(used, function{i, fd})
				}
			}
		}
	}
	return all, used
}

// body changes one function body in one of five ways.
func body(s *source) *change.Change {
	l := s.anyPackage()
	if l == nil {
		return nil
	}
	all, used := s.functions(l)
	f, ok := pick(s, all, used, 80)
	if !ok || s.cfg.OnlyUsed && len(used) == 0 {
		return nil
	}
	ways := []func(*source, *checked, function) []span{operators, negatedIfs, literalsInBody, removedStatements, returnsAtOnce}
	spans := ways[s.rng.IntN(len(ways))](s, l, f)
	x, ok := pick(s, spans, nil, 0)
	if !ok {
		return nil
	}
	x.file = f.file
	c := s.replace(l, x)
	if c != nil {
		c.Desc = f.decl.Name.Name + ": " + c.Desc
	}
	return c
}

var opposite = map[token.Token]string{token.EQL: "!=", token.NEQ: "==", token.LSS: ">=",
	token.GEQ: "<", token.GTR: "<=", token.LEQ: ">", token.LAND: "||", token.LOR: "&&",
	token.ADD: "-", token.SUB: "+"}

func operators(s *source, l *checked, f function) (out []span) {
	ast.Inspect(f.decl.Body, func(n ast.Node) bool {
		if b, ok := n.(*ast.BinaryExpr); ok && opposite[b.Op] != "" {
			end := b.OpPos + token.Pos(len(b.Op.String()))
			out = append(out, span{from: b.OpPos, to: end, new: opposite[b.Op], what: "operator"})
		}
		return true
	})
	return out
}

func negatedIfs(s *source, l *checked, f function) (out []span) {
	ast.Inspect(f.decl.Body, func(n ast.Node) bool {
		if b, ok := n.(*ast.IfStmt); ok {
			x := span{file: f.file, from: b.Cond.Pos(), to: b.Cond.End(), what: "negated if"}
			x.new = "!(" + s.code(l, x) + ")"
			out = append(out, x)
		}
		return true
	})
	return out
}

func literalsInBody(s *source, l *checked, f function) []span { return literals(f.decl.Body) }

// literals are the numbers, strings and truth values under a node, each with another value.
func literals(node ast.Node) (out []span) {
	ast.Inspect(node, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.Field, *ast.ImportSpec:
			return false
		case *ast.BasicLit:
			if v, ok := other(x); ok {
				out = append(out, span{from: x.Pos(), to: x.End(), new: v, what: "literal"})
			}
		case *ast.Ident:
			if x.Name == "true" || x.Name == "false" {
				v := strconv.FormatBool(x.Name != "true")
				out = append(out, span{from: x.Pos(), to: x.End(), new: v, what: "true/false"})
			}
		}
		return true
	})
	return out
}

func other(lit *ast.BasicLit) (string, bool) {
	switch lit.Kind {
	case token.INT:
		v, err := strconv.ParseInt(strings.ReplaceAll(lit.Value, "_", ""), 0, 62)
		return strconv.FormatInt(v+1, 10), err == nil
	case token.STRING:
		return lit.Value[:len(lit.Value)-1] + "x" + lit.Value[len(lit.Value)-1:], true
	}
	return "", false
}

func removedStatements(s *source, l *checked, f function) (out []span) {
	remove := func(n ast.Node) {
		out = append(out, span{from: n.Pos(), to: n.End(), what: "removed statement"})
	}
	ast.Inspect(f.decl.Body, func(n ast.Node) bool {
		switch b := n.(type) {
		case *ast.ExprStmt, *ast.IncDecStmt:
			remove(b)
		case *ast.AssignStmt:
			if b.Tok != token.DEFINE {
				remove(b)
			}
		}
		return true
	})
	return out
}

// returnsAtOnce puts a return of zero values at the start of the function.
func returnsAtOnce(s *source, l *checked, f function) []span {
	statement := "return"
	if results := f.decl.Type.Results; results != nil {
		var declare, names []string
		for _, field := range results.List {
			for range max(len(field.Names), 1) {
				name := fmt.Sprintf("zz%d", len(names))
				kind := s.code(l, span{file: f.file, from: field.Type.Pos(), to: field.Type.End()})
				declare, names = append(declare, "var "+name+" "+kind), append(names, name)
			}
		}
		statement = "{ " + strings.Join(declare, "; ") + "; return " + strings.Join(names, ", ") + " }"
	}
	at := f.decl.Body.Lbrace + 1
	return []span{{from: at, to: at, new: " " + statement + "; ", what: "returns at once"}}
}

// comment adds one line at the top of a source file: nothing changes but line numbers.
func comment(s *source) *change.Change {
	l := s.anyPackage()
	if l == nil || len(l.names) == 0 {
		return nil
	}
	i := s.rng.IntN(len(l.names))
	path := s.rel(l.p.Dir) + "/" + l.names[i]
	return &change.Change{Sub: "one line", Where: path, Desc: "a comment line on top",
		Edits: []change.Edit{{Op: change.Sub, Path: path, New: "// zz\n"}}}
}
