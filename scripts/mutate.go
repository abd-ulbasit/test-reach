//go:build ignore

// Mutate checks the tests of a package: it changes one small thing at a time in a private copy
// and runs the tests. A change that no test notices is printed, and needs a test or a reason.
//
//	go run scripts/mutate.go -pkg internal/rule [-par 4] [-allow scripts/mutate-allowed.txt]
package main

import (
	"context"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type change struct {
	file       string
	start, end int
	text, what string
}

var swaps = map[token.Token]string{
	token.EQL: "!=", token.NEQ: "==", token.LAND: "||", token.LOR: "&&",
	token.LSS: "<=", token.LEQ: "<", token.GTR: ">=", token.GEQ: ">", token.ADD: "-", token.SUB: "+",
}

func main() {
	pkg := flag.String("pkg", "internal/rule", "package folder")
	par := flag.Int("par", 4, "changes tested at the same time")
	allow := flag.String("allow", "scripts/mutate-allowed.txt", "changes that are known to be harmless, one per line, with a reason after a tab")
	flag.Parse()
	changes := find(*pkg)
	allowed := readAllowed(*allow)
	jobs := make(chan change)
	var mu sync.Mutex
	var wg sync.WaitGroup
	survived := 0
	for range *par {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for c := range jobs {
				if caught(*pkg, c) {
					continue
				}
				mu.Lock()
				if why := allowed[c.what]; why != "" {
					fmt.Printf("allowed   %s (%s)\n", c.what, why)
				} else {
					fmt.Printf("SURVIVED  %s\n", c.what)
					survived++
				}
				mu.Unlock()
			}
		}()
	}
	for _, c := range changes {
		jobs <- c
	}
	close(jobs)
	wg.Wait()
	fmt.Printf("%d changes, %d survived\n", len(changes), survived)
	if survived > 0 || len(changes) == 0 {
		os.Exit(1)
	}
}

func readAllowed(path string) map[string]string {
	out := map[string]string{}
	b, err := os.ReadFile(path)
	if err != nil {
		return out
	}
	for _, l := range strings.Split(string(b), "\n") {
		if what, why, ok := strings.Cut(l, "\t"); ok {
			out[what] = why
		}
	}
	return out
}

func find(pkg string) []change {
	files, _ := filepath.Glob(filepath.Join(pkg, "*.go"))
	var out []change
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			panic(err)
		}
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, f, src, 0)
		if err != nil {
			panic(err)
		}
		add := func(from, to token.Pos, text string) {
			p, q := fset.Position(from), fset.Position(to)
			line := strings.TrimSpace(strings.Split(string(src), "\n")[p.Line-1])
			what := fmt.Sprintf("%s: `%s`: `%s` in column %d became `%s`", filepath.Base(f), line, short(string(src[p.Offset:q.Offset])), p.Column, text)
			out = append(out, change{f, p.Offset, q.Offset, text, what})
		}
		ast.Inspect(file, func(n ast.Node) bool { visit(n, add); return true })
	}
	return out
}

func short(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	return s[:min(len(s), 60)]
}

// visit offers the changes for one piece of syntax.
func visit(n ast.Node, add func(from, to token.Pos, text string)) {
	switch x := n.(type) {
	case *ast.BinaryExpr:
		if s, ok := swaps[x.Op]; ok {
			add(x.OpPos, x.OpPos+token.Pos(len(x.Op.String())), s)
		}
	case *ast.Ident:
		if x.Name == "true" {
			add(x.Pos(), x.End(), "false")
		} else if x.Name == "false" {
			add(x.Pos(), x.End(), "true")
		}
	case *ast.UnaryExpr:
		if x.Op == token.NOT {
			add(x.OpPos, x.OpPos+1, "")
		}
	case *ast.BlockStmt:
		for _, s := range x.List {
			removal(s, add)
		}
	case *ast.CaseClause:
		for _, s := range x.Body {
			removal(s, add)
		}
	}
}

func removal(s ast.Stmt, add func(from, to token.Pos, text string)) {
	switch s := s.(type) {
	case *ast.ExprStmt, *ast.IncDecStmt:
		add(s.Pos(), s.End(), "")
	case *ast.AssignStmt:
		if s.Tok != token.DEFINE {
			add(s.Pos(), s.End(), "")
		}
	case *ast.BranchStmt:
		if s.Tok == token.CONTINUE {
			add(s.Pos(), s.End(), "")
		}
	}
}

// caught applies one change in an overlay, so the source folder is never touched.
func caught(pkg string, c change) bool {
	dir, err := os.MkdirTemp("", "mutate")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(dir)
	src, err := os.ReadFile(c.file)
	if err != nil {
		panic(err)
	}
	abs, err := filepath.Abs(c.file)
	if err != nil {
		panic(err)
	}
	changed := filepath.Join(dir, "x.go")
	overlay := filepath.Join(dir, "overlay.json")
	must(os.WriteFile(changed, []byte(string(src[:c.start])+c.text+string(src[c.end:])), 0o644))
	must(os.WriteFile(overlay, fmt.Appendf(nil, `{"Replace":{%q:%q}}`, abs, changed), 0o644))
	ctx, stop := context.WithTimeout(context.Background(), 60*time.Second)
	defer stop()
	cmd := exec.CommandContext(ctx, "go", "test", "-p", "1", "-count=1", "-timeout=20s", "-vet=off", "-overlay", overlay, "./"+pkg)
	return cmd.Run() != nil
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}
