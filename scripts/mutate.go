//go:build ignore

// Mutate checks the tests of a package: it changes one small thing at a time and runs the tests.
// A change that no test notices is printed, and needs a test or a written reason.
//
// All changes are compiled into one test program, each behind a switch, so there is one build and
// then one short run per change. The source folder is never touched.
//
//	go run scripts/mutate.go -pkg internal/rule [-files a.go,b.go] [-par 4] [-run REGEXP] [-list]
//
// Every change runs the chosen tests once, so for a package whose tests compile programs pick
// the files that decide something and the tests that are fast:
//
//	go run scripts/mutate.go -pkg internal/objects -files diff.go,query.go,program.go,link.go,linker.go \
//	  -run 'Compare|Reach|Callers|Load|SplitEdge|ParseLinker|SplitLinkFlags|Stripped|Fingerprint|Assemble|Trim|NamesAre'
//	go run scripts/mutate.go -pkg internal/snap -files report.go,tree.go \
//	  -run 'Report|ExecutableBit|Tree|EditWhileCompiling'
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// The switch and its helpers, added to the package under test. Change number 0 is no change.
const helpers = `
import (
	"cmp"
	"os"
	"strconv"
)

var mutantNumber, _ = strconv.Atoi(os.Getenv("MUTANT"))

func mutantOn(n int) bool { return n == mutantNumber }

func mutantLess[T cmp.Ordered](n int, a, b T) bool      { return a < b || mutantOn(n) && a == b }
func mutantLessEqual[T cmp.Ordered](n int, a, b T) bool { return a < b || !mutantOn(n) && a == b }

func mutantAnd(n int, a bool, b func() bool) bool {
	if mutantOn(n) {
		return a || b()
	}
	return a && b()
}

func mutantOr(n int, a bool, b func() bool) bool {
	if mutantOn(n) {
		return a && b()
	}
	return a || b()
}

func mutantAdd[T int | int64](n int, a, b T) T {
	if mutantOn(n) {
		return a - b
	}
	return a + b
}
`

// insertions are texts to put into a file. At one place, ends come before beginnings, inner ends
// before outer ends, and outer beginnings before inner ones.
type insertions struct {
	begin, end map[int]string
	replace    map[int]string // start of an operator -> text instead of it
	length     map[int]int
}

type finder struct {
	changes []string // change number n is changes[n-1]
	fset    *token.FileSet
	src     []byte
	in      insertions
}

func main() {
	pkg := flag.String("pkg", "internal/rule", "package folder")
	par := flag.Int("par", 4, "changes tested at the same time")
	run := flag.String("run", "", "only these tests, as for go test -run")
	allow := flag.String("allow", "scripts/mutate-allowed.txt", "changes that are known to be harmless, one per line, with a reason after a tab")
	only := flag.String("files", "", "change only these files of the package, comma separated; empty for all")
	list := flag.Bool("list", false, "only build the changes and print them, run nothing")
	flag.Parse()
	dir, err := os.MkdirTemp("", "mutate")
	must(err)
	defer os.RemoveAll(dir)
	changes, program := build(*pkg, dir, *only)
	if *list {
		fmt.Printf("%s\n%d changes\n", strings.Join(changes, "\n"), len(changes))
		return
	}
	start := time.Now()
	if v, out := try(*pkg, program, *run, 0, 5*time.Minute); v != passed {
		fmt.Printf("the tests do not pass without any change:\n%s", out)
		os.Exit(1)
	}
	limit := max(20*time.Second, 20*time.Since(start))
	verdicts := make([]verdict, len(changes)+1)
	jobs := make(chan int)
	var wg sync.WaitGroup
	for range *par {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for n := range jobs {
				verdicts[n], _ = try(*pkg, program, *run, n, limit)
			}
		}()
	}
	for n := range changes {
		jobs <- n + 1
	}
	close(jobs)
	wg.Wait()
	if !report(changes, verdicts, readAllowed(*allow)) {
		os.RemoveAll(dir)
		os.Exit(1)
	}
}

func report(changes []string, verdicts []verdict, allowed map[string]string) bool {
	count := map[verdict]int{}
	survived := 0
	for i, what := range changes {
		v := verdicts[i+1]
		count[v]++
		switch {
		case v == hung:
			fmt.Printf("HUNG      %s\n", what)
		case v == passed && allowed[what] != "":
			fmt.Printf("allowed   %s (%s)\n", what, allowed[what])
		case v == passed:
			fmt.Printf("SURVIVED  %s\n", what)
			survived++
		}
	}
	fmt.Printf("%d changes: %d caught, %d ran into the time limit, %d allowed, %d survived\n", len(changes), count[caught], count[hung], count[passed]-survived, survived)
	return survived == 0 && len(changes) > 0
}

type verdict int

const (
	caught verdict = iota
	passed
	hung // no answer: listed by name, because a slow machine looks the same as an endless loop
)

func try(pkg, program, run string, n int, limit time.Duration) (verdict, string) {
	ctx, stop := context.WithTimeout(context.Background(), limit)
	defer stop()
	cmd := exec.CommandContext(ctx, program, "-test.run", run, "-test.failfast")
	cmd.Dir = pkg
	cmd.Env = append(os.Environ(), fmt.Sprintf("MUTANT=%d", n))
	out, err := cmd.CombinedOutput()
	switch {
	case ctx.Err() != nil:
		return hung, string(out)
	case err == nil:
		return passed, string(out)
	}
	return caught, string(out)
}

// build compiles the tests with all changes in them.
func build(pkg, dir, only string) ([]string, string) {
	files, err := filepath.Glob(filepath.Join(pkg, "*.go"))
	must(err)
	f := &finder{}
	replace := map[string]string{}
	name := ""
	wanted := strings.FieldsFunc(only, func(r rune) bool { return r == ',' })
	for _, w := range wanted {
		if !slices.Contains(files, filepath.Join(pkg, w)) || strings.HasSuffix(w, "_test.go") {
			must(fmt.Errorf("-files: %s has no source file %q", pkg, w))
		}
	}
	for i, path := range files {
		if len(wanted) > 0 && !slices.Contains(wanted, filepath.Base(path)) {
			continue
		}
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		abs, err := filepath.Abs(path)
		must(err)
		changed := filepath.Join(dir, fmt.Sprintf("f%d.go", i))
		text, pkgName := f.file(path)
		must(os.WriteFile(changed, text, 0o644))
		replace[abs], name = changed, pkgName
	}
	if name == "" {
		must(fmt.Errorf("no source files in %s", pkg))
	}
	abs, err := filepath.Abs(filepath.Join(pkg, "mutant_switch.go"))
	must(err)
	replace[abs] = filepath.Join(dir, "switch.go")
	must(os.WriteFile(replace[abs], []byte("package "+name+"\n"+helpers), 0o644))
	overlay, err := json.Marshal(map[string]any{"Replace": replace})
	must(err)
	must(os.WriteFile(filepath.Join(dir, "overlay.json"), overlay, 0o644))
	program := filepath.Join(dir, "tests")
	out, err := exec.Command("go", "test", "-c", "-vet=off", "-overlay", filepath.Join(dir, "overlay.json"), "-o", program, "./"+pkg).CombinedOutput()
	if err != nil {
		fmt.Printf("the tests with all changes in them do not compile:\n%s", out)
		os.Exit(1)
	}
	return f.changes, program
}

func (f *finder) file(path string) ([]byte, string) {
	var err error
	f.src, err = os.ReadFile(path)
	must(err)
	f.fset = token.NewFileSet()
	f.in = insertions{map[int]string{}, map[int]string{}, map[int]string{}, map[int]int{}}
	file, err := parser.ParseFile(f.fset, path, f.src, 0)
	must(err)
	ast.Inspect(file, func(n ast.Node) bool {
		if d, ok := n.(*ast.GenDecl); ok && d.Tok != token.VAR {
			return false // constants and types cannot hold a switch
		}
		f.visit(n)
		return true
	})
	return f.render(), file.Name.Name
}

func (f *finder) render() []byte {
	var out bytes.Buffer
	for i := 0; i <= len(f.src); i++ {
		out.WriteString(f.in.end[i])
		out.WriteString(f.in.begin[i])
		if t, ok := f.in.replace[i]; ok {
			out.WriteString(t)
			i += f.in.length[i] - 1
			continue
		}
		if i < len(f.src) {
			out.WriteByte(f.src[i])
		}
	}
	return out.Bytes()
}

// add notes one change and gives its number.
func (f *finder) add(from, to token.Pos, became string) int {
	p, q := f.fset.Position(from), f.fset.Position(to)
	line := strings.TrimSpace(strings.Split(string(f.src), "\n")[p.Line-1])
	was := strings.Join(strings.Fields(string(f.src[p.Offset:q.Offset])), " ")
	f.changes = append(f.changes, fmt.Sprintf("%s: `%s`: `%s` in column %d became `%s`", filepath.Base(p.Filename), line, was[:min(len(was), 60)], p.Column, became))
	return len(f.changes)
}

// wrap puts text around a piece of source. The walk goes from outer to inner pieces.
func (f *finder) wrap(from, to token.Pos, begin, end string) {
	a, b := f.fset.Position(from).Offset, f.fset.Position(to).Offset
	f.in.begin[a] += begin
	f.in.end[b] = end + f.in.end[b]
}

func (f *finder) visit(n ast.Node) {
	switch x := n.(type) {
	case *ast.BinaryExpr:
		f.binary(x)
	case *ast.Ident:
		if x.Name == "true" || x.Name == "false" {
			f.flip(x, x.Pos(), x.End(), map[string]string{"true": "false", "false": "true"}[x.Name])
		}
	case *ast.UnaryExpr:
		if x.Op == token.NOT {
			f.flip(x, x.OpPos, x.OpPos+1, "")
		}
	case *ast.BlockStmt:
		for _, s := range x.List {
			f.removal(s)
		}
	case *ast.CaseClause:
		for _, s := range x.Body {
			f.removal(s)
		}
	}
}

func (f *finder) flip(x ast.Expr, from, to token.Pos, became string) {
	f.wrap(x.Pos(), x.End(), "((", fmt.Sprintf(") != mutantOn(%d))", f.add(from, to, became)))
}

var calls = map[token.Token][2]string{ // operator -> what it becomes, helper
	token.LSS: {"<=", "mutantLess"}, token.LEQ: {"<", "mutantLessEqual"},
	token.LAND: {"||", "mutantAnd"}, token.LOR: {"&&", "mutantOr"}, token.ADD: {"-", "mutantAdd"},
}

func (f *finder) binary(x *ast.BinaryExpr) {
	end := x.OpPos + token.Pos(len(x.Op.String()))
	switch x.Op {
	case token.EQL:
		f.flip(x, x.OpPos, end, "!=")
	case token.NEQ:
		f.flip(x, x.OpPos, end, "==")
	case token.GTR: // a > b is not a <= b
		n := f.add(x.OpPos, end, ">=")
		f.call(x, fmt.Sprintf("!mutantLessEqual(%d, ", n), "", ")")
	case token.GEQ:
		n := f.add(x.OpPos, end, ">")
		f.call(x, fmt.Sprintf("!mutantLess(%d, ", n), "", ")")
	case token.LSS, token.LEQ:
		n := f.add(x.OpPos, end, calls[x.Op][0])
		f.call(x, fmt.Sprintf("%s(%d, ", calls[x.Op][1], n), "", ")")
	case token.LAND, token.LOR:
		n := f.add(x.OpPos, end, calls[x.Op][0])
		f.call(x, fmt.Sprintf("%s(%d, ", calls[x.Op][1], n), "func() bool { return (", ") })")
	case token.ADD:
		if isInt(x.X) || isInt(x.Y) { // without types, a literal is the sure sign of a number
			n := f.add(x.OpPos, end, "-")
			f.call(x, fmt.Sprintf("mutantAdd(%d, ", n), "", ")")
		}
	}
}

func isInt(x ast.Expr) bool {
	l, ok := x.(*ast.BasicLit)
	return ok && l.Kind == token.INT
}

// call turns "A op B" into "begin A , middle B end".
func (f *finder) call(x *ast.BinaryExpr, begin, middle, end string) {
	f.wrap(x.Pos(), x.End(), begin, end)
	op := f.fset.Position(x.OpPos).Offset
	f.in.replace[op], f.in.length[op] = ",", len(x.Op.String())
	f.in.begin[f.fset.Position(x.Y.Pos()).Offset] += middle
}

func (f *finder) removal(s ast.Stmt) {
	switch s := s.(type) {
	case *ast.ExprStmt, *ast.IncDecStmt:
	case *ast.AssignStmt:
		if s.Tok == token.DEFINE {
			return
		}
	case *ast.BranchStmt:
		if s.Tok != token.CONTINUE {
			return
		}
	default:
		return
	}
	f.wrap(s.Pos(), s.End(), fmt.Sprintf("if !mutantOn(%d) { ", f.add(s.Pos(), s.End(), "")), " }")
}

func readAllowed(path string) map[string]string {
	b, err := os.ReadFile(path)
	must(err)
	out := map[string]string{}
	for _, l := range slices.DeleteFunc(strings.Split(string(b), "\n"), func(l string) bool { return l == "" }) {
		what, why, ok := strings.Cut(l, "\t")
		if !ok || why == "" {
			must(fmt.Errorf("%s: no reason after a tab in %q", path, l))
		}
		out[what] = why
	}
	return out
}

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "mutate:", err)
		os.Exit(1)
	}
}
