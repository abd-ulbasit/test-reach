package snap

// Asks the go command what a program is made of.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"

	"testreach/internal/objects"
)

type listModule struct {
	Path, Version, Sum string
	Main               bool
	Replace            *listModule
	GoMod              string
}

type listPackage struct {
	Dir, ImportPath, Name, Export, BuildID, ForTest string
	DefaultGODEBUG                                  string
	Standard                                        bool
	DepOnly                                         bool
	Deps                                            []string
	Module                                          *listModule
	Error                                           *struct{ Err string }

	GoFiles, CgoFiles, CFiles, CXXFiles, MFiles, HFiles, FFiles, SFiles []string
	SwigFiles, SwigCXXFiles, SysoFiles, EmbedFiles                      []string
}

func (p *listPackage) sources() []string {
	return slices.Concat(p.GoFiles, p.CgoFiles, p.CFiles, p.CXXFiles, p.MFiles, p.HFiles, p.FFiles, p.SFiles, p.SwigFiles, p.SwigCXXFiles, p.SysoFiles, p.EmbedFiles)
}

// plain drops the " [x.test]" of a package recompiled for a test.
func plain(path string) string {
	p, _, _ := strings.Cut(path, " ")
	return p
}

// buildArgs are the flags of the snapshot. The build and every go list get the same.
func (t *taker) buildArgs(ldflags string) []string {
	args := []string{"-trimpath", "-buildvcs=false"}
	if t.o.Tags != "" {
		args = append(args, "-tags="+t.o.Tags)
	}
	if ldflags != "" {
		args = append(args, "-ldflags="+ldflags)
	}
	return append(args, t.flags...)
}

// list asks what a pattern is made of, without compiling anything.
func (t *taker) list(pattern string, test bool) ([]*listPackage, error) {
	args := append([]string{"list", "-deps", "-json"}, t.buildArgs(t.ldflags)...)
	if test {
		args = append(args, "-test")
	}
	out, err := t.run("go", append(args, "--", pattern)...)
	if err != nil {
		return nil, err
	}
	var all []*listPackage
	d := json.NewDecoder(bytes.NewReader(out))
	for {
		p := &listPackage{}
		if err := d.Decode(p); errors.Is(err, io.EOF) {
			return all, nil
		} else if err != nil {
			return nil, fmt.Errorf("reading go list output: %w", err)
		}
		if p.Error != nil {
			return nil, fmt.Errorf("package %s: %s", p.ImportPath, p.Error.Err)
		}
		all = append(all, p)
	}
}

// roots picks the main packages a pattern stands for.
func roots(all []*listPackage, test bool) []*listPackage {
	var out []*listPackage
	for _, p := range all {
		switch {
		case test && p.Name == "main" && p.ForTest == "" && strings.HasSuffix(p.ImportPath, ".test") && !p.DepOnly:
			out = append(out, p)
		case !test && p.Name == "main" && !p.DepOnly:
			out = append(out, p)
		}
	}
	return out
}

// target is one program to describe, and the packages it is made of.
type target struct {
	pkg    string // what go build or go test -c is given
	test   bool
	root   *listPackage
	byPath map[string]*listPackage
}

// targets finds the programs a pattern names, without compiling anything, and notes their
// source files so that they can be read before the compiler reads them.
func (t *taker) targets(pattern string, test bool) ([]target, error) {
	all, err := t.list(pattern, test)
	if err != nil {
		return nil, err
	}
	found := roots(all, test)
	if len(found) == 0 {
		return nil, fmt.Errorf("%s names no program (test binary: %v)", pattern, test)
	}
	byPath := map[string]*listPackage{}
	for _, p := range all {
		byPath[p.ImportPath] = p
		t.sources(p, t.files)
	}
	var out []target
	for _, root := range found {
		pkg := root.ImportPath
		if test {
			pkg = strings.TrimSuffix(pkg, ".test")
		}
		out = append(out, target{pkg, test, root, byPath})
	}
	return out, nil
}

// moduleLine is one entry of the module list.
func moduleLine(m *listModule) string {
	line := m.Path + " " + m.Version + " " + m.Sum
	if r := m.Replace; r != nil {
		line += " => " + r.Path + " " + r.Version + " " + r.Sum
	}
	return line
}

func (t *taker) load(s *Snapshot, what target, archives map[string]string, in objects.Input) error {
	root := what.root
	in.Root, in.GoDebug, in.Go, in.Env, in.CacheDir = root.ImportPath, root.DefaultGODEBUG, "go", t.env, t.o.CacheDir
	var err error
	if in.LdFlags, err = splitFlags(t.ldflags); err != nil {
		return err
	}
	modules := map[string]bool{}
	compiled := map[string]bool{}
	pkgs := []*listPackage{root}
	for _, d := range root.Deps {
		if d == "unsafe" {
			continue
		}
		p := what.byPath[d]
		if p == nil || archives[plain(d)] == "" {
			return fmt.Errorf("%s needs %s, and the build linked no archive for it", root.ImportPath, d)
		}
		in.Deps = append(in.Deps, objects.Archive{Pkg: plain(d), File: archives[plain(d)]})
		pkgs = append(pkgs, p)
	}
	if len(in.Deps)+1 != len(archives) {
		return fmt.Errorf("%s: the build linked %d archives, go list names %d packages", root.ImportPath, len(archives), len(in.Deps)+1)
	}
	for _, p := range pkgs {
		if m := p.Module; m != nil && !m.Main {
			modules[moduleLine(m)] = true
		}
		t.sources(p, compiled)
	}
	in.Modules = sorted(modules)
	program, err := objects.Load(in)
	if err != nil {
		return err
	}
	if s.Programs[root.ImportPath] != nil {
		return fmt.Errorf("program %s named twice", root.ImportPath)
	}
	s.Programs[root.ImportPath] = program
	t.moduleFiles(compiled)
	var rel []string
	for f := range compiled {
		t.files[f] = true
		r, err := filepath.Rel(t.root, f)
		if err != nil {
			return err
		}
		rel = append(rel, filepath.ToSlash(r))
	}
	slices.Sort(rel)
	s.Compiled[root.ImportPath] = rel
	return nil
}

// moduleFiles adds the files that say which modules are built.
func (t *taker) moduleFiles(into map[string]bool) {
	for _, f := range []string{"go.mod", "go.sum", "go.work", "go.work.sum", "vendor/modules.txt"} {
		for dir := t.dir; strings.HasPrefix(dir+"/", t.root+"/"); dir = filepath.Dir(dir) {
			if exists(filepath.Join(dir, f)) {
				into[filepath.Join(dir, f)] = true
			}
		}
	}
}

// sources adds the files of a package that belong to the project: those inside the source
// folder, and those of modules replaced by a local folder outside it. The standard library and
// downloaded modules are pinned by the Go version and the module list.
func (t *taker) sources(p *listPackage, into map[string]bool) {
	m := p.Module
	local := m != nil && (m.Main || m.Replace != nil && m.Replace.Version == "")
	if p.Standard || !(local || strings.HasPrefix(p.Dir+"/", t.root+"/")) {
		return
	}
	for _, f := range p.sources() {
		if !filepath.IsAbs(f) {
			f = filepath.Join(p.Dir, f)
		}
		// Generated files, such as a test main, live in the build cache.
		if !strings.HasPrefix(f, t.goEnv["GOCACHE"]+"/") {
			into[f] = true
		}
	}
	if local && m.GoMod != "" {
		into[m.GoMod] = true
	}
}

// linkerFlags takes every -ldflags out of the caller's build flags and gives the one the
// linker would get: as in go build, the last one wins. A form for other packages than the
// program cannot be passed to our own link, so it is refused.
func linkerFlags(first string, flags []string) (ldflags string, others []string, err error) {
	given := []string{}
	if first != "" {
		given = append(given, first)
	}
	for i := 0; i < len(flags); i++ {
		name, value, joined := strings.Cut(strings.TrimPrefix(flags[i], "-"), "=")
		switch {
		case strings.TrimPrefix(name, "-") != "ldflags":
			others = append(others, flags[i])
		case joined:
			given = append(given, value)
		case i+1 < len(flags):
			i++
			given = append(given, flags[i])
		default:
			return "", nil, fmt.Errorf("-ldflags without a value")
		}
	}
	for _, v := range given {
		v = strings.TrimPrefix(strings.TrimSpace(v), "all=")
		if v != "" && !strings.HasPrefix(v, "-") && !strings.HasPrefix(v, "'") && !strings.HasPrefix(v, `"`) {
			return "", nil, fmt.Errorf("-ldflags %q: only flags for all packages or for the program are read", v)
		}
		ldflags = v
	}
	return ldflags, others, nil
}

// buildLdFlags is the part of the linker flags that goes into Snapshot.Build. The -X values are
// left out: they are compared one by one as LinkVars, and do not make every test run.
func buildLdFlags(ldflags string) (string, error) {
	words, err := splitFlags(ldflags)
	if err != nil {
		return "", err
	}
	_, rest := objects.SplitLinkFlags(words)
	if len(rest) == 0 {
		return "", nil
	}
	return fmt.Sprintf("%q", rest), nil
}

// splitFlags splits a flag string the way the go command does: at spaces, except inside quotes.
func splitFlags(s string) ([]string, error) {
	var out []string
	for s = strings.TrimSpace(s); s != ""; s = strings.TrimSpace(s) {
		if q := s[0]; q == '\'' || q == '"' {
			i := strings.IndexByte(s[1:], q)
			if i < 0 {
				return nil, fmt.Errorf("unfinished quote in flags %q", s)
			}
			out, s = append(out, s[1:1+i]), s[i+2:]
			continue
		}
		i := strings.IndexAny(s, " \t\n")
		if i < 0 {
			i = len(s)
		}
		out, s = append(out, s[:i]), s[i:]
	}
	return out, nil
}
