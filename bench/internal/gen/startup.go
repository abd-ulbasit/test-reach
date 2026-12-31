package gen

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"testreach/bench/internal/change"
)

// upset is a statement that changes the value of a package variable, and what it needs.
func (s *source) upset(v *types.Var) (statement, extra string) {
	n := v.Name()
	switch t := v.Type().Underlying().(type) {
	case *types.Basic:
		switch {
		case t.Info()&types.IsBoolean != 0:
			return n + " = !" + n, ""
		case t.Info()&types.IsNumeric != 0:
			return n + "++", ""
		case t.Info()&types.IsString != 0:
			return n + ` += "x"`, ""
		}
	case *types.Slice:
		if s.rng.IntN(2) == 0 {
			return "if len(" + n + ") > 0 { " + n + " = " + n + "[1:] }", ""
		}
		return n + " = nil", ""
	case *types.Map:
		if s.rng.IntN(2) == 0 {
			return "clear(" + n + ")", ""
		}
		return n + " = nil", ""
	case *types.Pointer, *types.Signature, *types.Interface, *types.Chan:
		return n + " = nil", ""
	}
	return "zzZero(&" + n + ")", "\nfunc zzZero[T any](p *T) { var z T; *p = z }"
}

func (s *source) variable(l *checked) (*types.Var, bool) {
	uses := s.used(l)
	var all, used []*types.Var
	for _, name := range l.types.Scope().Names() {
		if v, ok := l.types.Scope().Lookup(name).(*types.Var); ok && name != "_" {
			all = append(all, v)
			if uses[v] {
				used = append(used, v)
			}
		}
	}
	return pick(s, all, used, 80)
}

func newInit(s *source) *change.Change     { return startCode(s, "new init()") }
func newStartVar(s *source) *change.Change { return startCode(s, "new package variable with code") }

func startCode(s *source, what string) *change.Change {
	l := s.anyPackage()
	if l == nil {
		return nil
	}
	v, ok := s.variable(l)
	if !ok {
		return nil
	}
	statement, extra := s.upset(v)
	decl := "func init() { " + statement + " }"
	if what != "new init()" {
		decl = "var zzNew = func() int { " + statement + "; return 1 }()"
	}
	return s.newFile(l, "zz_new.go", decl+extra, what, decl)
}

// testStart adds init() or TestMain to the test files of a package of the module.
func testStart(s *source) *change.Change {
	var with []*pkg
	for _, p := range s.main {
		compiled := s.cfg.TestPackages == nil || slices.Contains(s.cfg.TestPackages, p.ImportPath)
		if compiled && len(p.TestGoFiles)+len(p.XTestGoFiles) > 0 {
			with = append(with, p)
		}
	}
	p, ok := pick(s, with, nil, 0)
	if !ok {
		return nil
	}
	files := append(slices.Clone(p.TestGoFiles), p.XTestGoFiles...)
	first, err := parser.ParseFile(token.NewFileSet(), filepath.Join(p.Dir, files[0]), nil, parser.PackageClauseOnly)
	if err != nil {
		return nil
	}
	statement, imports, extra := s.testStatement(p, first.Name.Name)
	if statement == "" {
		return nil
	}
	sub, body := "init() in a test file", "func init() { "+statement+" }"
	if s.rng.IntN(3) == 0 && !s.hasTestMain(p, files) {
		sub = "new TestMain"
		body = "func TestMain(m *testing.M) { " + statement + "; os.Exit(m.Run()) }"
		imports = append(imports, "os", "testing")
	}
	slices.Sort(imports)
	text := "package " + first.Name.Name + "\n\n"
	for _, i := range slices.Compact(imports) {
		text += "import " + strconv.Quote(i) + "\n"
	}
	path := s.rel(p.Dir) + "/zz_new_test.go"
	return &change.Change{Sub: sub, Where: s.rel(p.Dir), Desc: clip(body),
		Edits: []change.Edit{{Op: change.Write, Path: path, New: text + "\n" + body + extra + "\n"}}}
}

// testStatement changes a variable of the package, or a variable that the tests read.
func (s *source) testStatement(p *pkg, clause string) (statement string, imports []string, extra string) {
	if l := s.load(p); l != nil && clause == p.Name && s.rng.IntN(100) < 70 {
		if v, ok := s.variable(l); ok {
			statement, extra = s.upset(v)
			return statement, nil, extra
		}
	}
	name, ok := pick(s, s.cfg.TestEnv, nil, 0)
	if !ok {
		return "", nil, ""
	}
	return "os.Setenv(" + strconv.Quote(name) + `, "zz")`, []string{"os"}, ""
}

func (s *source) hasTestMain(p *pkg, files []string) bool {
	for _, f := range files {
		data, err := os.ReadFile(filepath.Join(p.Dir, f))
		if err != nil || strings.Contains(string(data), "func TestMain(") {
			return true
		}
	}
	return false
}

func isStartDecl(d ast.Decl) bool {
	switch x := d.(type) {
	case *ast.FuncDecl:
		return x.Recv == nil && x.Name.Name == "init"
	case *ast.GenDecl:
		return x.Tok == token.VAR && slices.ContainsFunc(x.Specs, func(s ast.Spec) bool {
			return len(s.(*ast.ValueSpec).Values) > 0
		})
	}
	return false
}
