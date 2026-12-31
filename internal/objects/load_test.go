package objects

// Load and assembly on a real small program, fast enough for every planted mistake.

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// smallProgram builds a program and gives what Load needs, the way snap collects it.
func smallProgram(t *testing.T, constant string) Input {
	t.Helper()
	dir := t.TempDir()
	for name, content := range map[string]string{
		"go.mod":  "module p\n\ngo 1.26\n",
		"main.go": "package main\n\nvar tests = []string{\"a\"}\n\nvar v = []int{" + constant + "}\n\n//go:noinline\nfunc f() int { return v[0] + len(tests) }\n\nvar hook = f\n\nfunc init() { println() }\n\nfunc main() { println(hook()) }\n\n//go:noinline\nfunc unused() int { return 7 }\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	env := append(os.Environ(), "GOOS=linux", "GOARCH=arm64", "CGO_ENABLED=0", "GOWORK=off", "GOFLAGS=")
	run := func(args ...string) string {
		cmd := exec.Command("go", args...)
		cmd.Dir, cmd.Env = dir, env
		out, err := cmd.Output()
		if err != nil {
			t.Fatal(args, err)
		}
		return string(out)
	}
	program := filepath.Join(dir, "program")
	run("build", "-trimpath", "-o", program, ".")
	in := Input{Root: "p", Go: "go", Env: env, Program: program, Symbols: program, CacheDir: filepath.Join(dir, "cache"), LdFlags: []string{"-X", "main.x=1"}, Modules: []string{"b 2", "a 1"}}
	for line := range strings.SplitSeq(strings.TrimSpace(run("list", "-trimpath", "-deps", "-export", "-f", "{{.ImportPath}} {{.Export}}", ".")), "\n") {
		pkg, file, _ := strings.Cut(line, " ")
		switch pkg {
		case "p":
			in.Main = file
		case "unsafe":
		default:
			in.Deps = append(in.Deps, Archive{pkg, file})
		}
	}
	return in
}

func TestLoad(t *testing.T) {
	in := smallProgram(t, "1")
	p, err := Load(in)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.SHA256) != 64 || p.LinkVars["main.x"] != "1" || !slices.Equal(p.Modules, []string{"a 1", "b 2"}) {
		t.Errorf("SHA256 %q, -X %v, modules %v", p.SHA256, p.LinkVars, p.Modules)
	}
	f, v, tests := p.Symbols["main.f<1>"], p.Symbols["main.v<0>"], p.Symbols["main.tests<0>"]
	if len(f) != 1 || len(v) != 1 || len(tests) != 1 {
		t.Fatal("main.f, main.v or main.tests is missing or double")
	}
	if f[0].Kind != Func || !slices.Contains(f[0].Refs, "main.v<0>") || v[0].Kind != Data || tests[0].Kind != Data {
		t.Errorf("f %v refs %v, v %v, tests %v", f[0].Kind, f[0].Refs, v[0].Kind, tests[0].Kind)
	}
	if got := p.Callers("main.f"); !slices.Equal(got, []string{"main.main"}) {
		t.Errorf("callers of f through the variable hook: %v", got)
	}
	if i := slices.Index(p.InitOrder, "main..inittask"); i < 0 || p.Symbols["main..inittask<0>"][0].Kind != InitTask {
		t.Errorf("start-up order: %v", p.InitOrder)
	}
	if len(p.Unexplained) == 0 || len(p.Unresolved) == 0 || !slices.IsSorted(p.Unresolved) {
		t.Errorf("unexplained %v, unresolved %v", p.Unexplained, p.Unresolved)
	}

	in.Test = true
	if p, err = Load(in); err != nil || p.Symbols["main.tests<0>"][0].Kind != TestList {
		t.Error("in a test binary main.tests is the list of tests", err)
	}
	// What an example should print, and whether in this order, stands in the list itself.
	if got := kindOf(true, "main", &rawSym{Name: "main.examples"}); got != Data {
		t.Errorf("the list of examples is of kind %d, want data", got)
	}
	// Our link must be the program that was built.
	in.Symbols = smallProgram(t, "1, 2, 3").Program
	in.LdFlags = nil
	if _, err := Load(in); err != nil {
		t.Error("the same functions were refused:", err)
	}
	other := filepath.Join(t.TempDir(), "main.go")
	if err := os.WriteFile(other, []byte("package main\n\nfunc main() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("go", "build", "-o", other+".program", other)
	cmd.Env = in.Env
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	in.Symbols = other + ".program"
	if _, err := Load(in); err == nil || !strings.Contains(err.Error(), in.Symbols) {
		t.Error("another program was accepted:", err)
	}
}

func TestLoadRefusesTwoArchivesOfAPackage(t *testing.T) {
	in := smallProgram(t, "1")
	in.Deps = append(in.Deps, in.Deps[0])
	if _, err := Load(in); err == nil {
		t.Error("loaded")
	}
}
