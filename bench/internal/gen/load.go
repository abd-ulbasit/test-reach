package gen

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"io/fs"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

// pkg is what "go list" says about one package.
type pkg struct {
	ImportPath, Export, Dir, Name string
	Standard                      bool
	Deps, GoFiles, TestGoFiles    []string
	XTestGoFiles, EmbedFiles      []string
	Module                        *struct{ Main bool }
}

// source is the project as the generator sees it.
type source struct {
	cfg    Config
	rng    *rand.Rand
	fset   *token.FileSet
	imp    types.Importer
	main   []*pkg // packages of the module under test
	libs   []*pkg // libraries in the tree
	byPath map[string]*pkg
	loaded map[string]*checked
	hit    map[string]bool // functions that a recorded test entered
	files  []string        // every file of the tree, relative, sorted
	counts map[string]int  // entered functions per package, counted once
	links  []string        // every symbolic link of the tree
	swaps  *[2][]pair      // every possible swap, and those that recorded tests use
}

func load(cfg Config) (*source, error) {
	s := &source{cfg: cfg, fset: token.NewFileSet(), byPath: map[string]*pkg{},
		loaded: map[string]*checked{}, hit: map[string]bool{}, counts: map[string]int{}}
	for _, f := range cfg.Usage.Funcs {
		s.hit[f] = true
	}
	s.imp = importer.ForCompiler(s.fset, "gc", func(path string) (io.ReadCloser, error) {
		p := s.byPath[path]
		if p == nil || p.Export == "" {
			return nil, fmt.Errorf("no export data for %s", path)
		}
		return os.Open(p.Export)
	})
	if err := s.list(); err != nil {
		return nil, err
	}
	return s, s.walk()
}

func (s *source) list() error {
	args := append([]string{"list", "-test", "-deps", "-export",
		"-json=ImportPath,Export,Dir,Name,Standard,Deps,Module,GoFiles,TestGoFiles,XTestGoFiles,EmbedFiles"}, s.cfg.Patterns...)
	cmd := exec.Command("go", args...)
	cmd.Dir = filepath.Join(s.cfg.Tree, s.cfg.Dir)
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOWORK=off")
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("go list: %w: %s", err, stderr.String())
	}
	tree, err := filepath.EvalSymlinks(s.cfg.Tree)
	if err != nil {
		return err
	}
	for d := json.NewDecoder(&stdout); d.More(); {
		p := &pkg{}
		if err := d.Decode(p); err != nil {
			return err
		}
		if strings.Contains(p.ImportPath, " [") || strings.HasSuffix(p.ImportPath, ".test") {
			continue
		}
		s.byPath[p.ImportPath] = p
		rel, inside := within(tree, p.Dir)
		if p.Standard || !inside {
			continue
		}
		p.Dir = filepath.Join(s.cfg.Tree, rel)
		if p.Module != nil && p.Module.Main && !strings.HasPrefix(rel, "vendor") {
			s.main = append(s.main, p)
		} else {
			s.libs = append(s.libs, p)
		}
	}
	byName := func(a, b *pkg) int { return strings.Compare(a.ImportPath, b.ImportPath) }
	slices.SortFunc(s.main, byName)
	slices.SortFunc(s.libs, byName)
	return nil
}

func within(tree, dir string) (string, bool) {
	rel, err := filepath.Rel(tree, dir)
	return rel, err == nil && filepath.IsLocal(rel)
}

func (s *source) walk() error {
	err := filepath.WalkDir(filepath.Join(s.cfg.Tree, s.cfg.Dir), func(path string, d fs.DirEntry, err error) error {
		if err == nil && d.IsDir() && d.Name() == ".git" {
			return fs.SkipDir
		}
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(s.cfg.Tree, path)
		if d.Type()&fs.ModeSymlink != 0 {
			s.links = append(s.links, rel)
		} else {
			s.files = append(s.files, rel)
		}
		return nil
	})
	sort.Strings(s.files)
	sort.Strings(s.links)
	return err
}

// checked is one package parsed and type-checked.
type checked struct {
	p     *pkg
	files []*ast.File
	names []string
	text  []string
	info  *types.Info
	types *types.Package
}

// check type-checks a package, with other content for some of its files.
func (s *source) check(p *pkg, over map[string]string) (*checked, error) {
	l := &checked{p: p, info: &types.Info{Defs: map[*ast.Ident]types.Object{},
		Uses: map[*ast.Ident]types.Object{}, Types: map[ast.Expr]types.TypeAndValue{}}}
	names := slices.Clone(p.GoFiles)
	for n := range over {
		if !slices.Contains(names, n) {
			names = append(names, n)
		}
	}
	sort.Strings(names)
	for _, name := range names {
		text, ok := over[name]
		if !ok {
			data, err := os.ReadFile(filepath.Join(p.Dir, name))
			if err != nil {
				return nil, err
			}
			text = string(data)
		}
		file, err := parser.ParseFile(s.fset, filepath.Join(p.Dir, name), text, parser.ParseComments|parser.SkipObjectResolution)
		if err != nil {
			return nil, err
		}
		l.files, l.names, l.text = append(l.files, file), append(l.names, name), append(l.text, text)
	}
	var first error
	config := types.Config{Importer: s.imp, FakeImportC: true, Error: func(e error) {
		if first == nil {
			first = e
		}
	}}
	l.types, _ = config.Check(p.ImportPath, s.fset, l.files, l.info)
	return l, first
}

func (s *source) load(p *pkg) *checked {
	if l, ok := s.loaded[p.ImportPath]; ok {
		return l
	}
	l, err := s.check(p, nil)
	if err != nil {
		l = nil
	}
	s.loaded[p.ImportPath] = l
	return l
}

// anyPackage picks a package: mostly of the module under test, the rest from libraries, each
// weighted by how many of its functions recorded tests entered.
func (s *source) anyPackage() *checked {
	group := s.main
	if len(s.libs) > 0 && (len(group) == 0 || s.rng.IntN(100) < 35) {
		group = s.libs
	}
	var weights []int
	total := 0
	for _, p := range group {
		w := 1 + min(s.hits(p), 60)
		if s.cfg.OnlyUsed && s.hits(p) == 0 {
			w = 0
		}
		weights, total = append(weights, w), total+w
	}
	if total == 0 {
		return nil
	}
	x := s.rng.IntN(total)
	for i, w := range weights {
		if x < w {
			return s.load(group[i])
		}
		x -= w
	}
	return nil
}
