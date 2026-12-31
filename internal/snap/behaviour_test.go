package snap

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"testreach/internal/objects"
	"testreach/internal/textid"
)

func TestLinkerValue(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	a := p.take(Options{LdFlags: "-X main.version=1"}).Programs[cmdProg]
	b := p.take(Options{LdFlags: "-X=main.version=2"}).Programs[cmdProg]
	check(t, describe(objects.Compare(a, b)), []string{"-X main.version"})
	key, ok := a.VarKey("main.version")
	if !ok {
		t.Fatal("the -X variable has no key")
	}
	if got := a.Reach(map[string]bool{key: true})["main.readData"]; !slices.Equal(got, []string{key}) {
		t.Errorf("readData reaches %v, want %s", got, key)
	}
}

// Only the -X values may differ without making every test run.
func TestLinkerFlagsInBuild(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	a := p.take(Options{LdFlags: "-s -X 'main.version=a b'"})
	b := p.take(Options{Flags: []string{"-ldflags=-X=main.version=1", "-ldflags", "-s -X main.version=2"}})
	r := Compare(a, b)
	if len(r.Build) != 0 {
		t.Errorf("Build differs in %v: %q and %q", r.Build, a.Build, b.Build)
	}
	check(t, describe(r.Programs[cmdProg]), []string{"-X main.version"})

	// The linker refuses a broken -X, so this half needs no build.
	for _, broken := range []string{"-X main.version", "-X=version=1", "-s -X"} {
		one, err := buildLdFlags(broken)
		must(t, err)
		other, err := buildLdFlags(broken + "x")
		must(t, err)
		if one == "" || one == other {
			t.Errorf("%q: Build gets %q and %q", broken, one, other)
		}
	}
	// A value of another flag is not an -X.
	if got, err := buildLdFlags("-extldflags -X=a.b=1"); err != nil || !strings.Contains(got, "a.b=1") {
		t.Errorf("value of -extldflags: %q %v", got, err)
	}
}

func TestQueries(t *testing.T) {
	t.Parallel()
	s := newProject(t).take(Options{})
	p := s.Programs[cmdProg]
	keys := map[string]bool{"main.swapA<0>": true, "main.files.files<0>": true}
	reach := p.Reach(keys)
	for f, want := range map[string]string{"main.readSwap": "main.swapA<0>", "main.readFiles": "main.files.files<0>"} {
		if !slices.Equal(reach[f], []string{want}) {
			t.Errorf("%s reaches %v, want %s", f, reach[f], want)
		}
	}
	if len(reach["main.readTake"]) != 0 {
		t.Errorf("readTake reaches %v, want nothing", reach["main.readTake"])
	}
	modinfo, ok := p.VarKey("runtime.modinfo")
	if !ok {
		t.Fatal("runtime.modinfo has no key")
	}
	if len(p.Reach(map[string]bool{modinfo: true})["runtime/debug.modinfo"]) == 0 {
		t.Error("the function that reads the module list does not reach it")
	}
	// ReadBuildInfo is only called through the func value in main.hook.
	if got := p.Callers("runtime/debug.ReadBuildInfo"); !slices.Equal(got, []string{"main.init.0"}) {
		t.Errorf("callers of ReadBuildInfo: %v", got)
	}
	if !p.Has("main.readSwap") || !p.Has("example.com/probe/asm.Add.abi0") || p.Has("main.probeUnused") {
		t.Error("Has gives the wrong answer")
	}
}

// The recorder records a program built by go build or go test -c. The snapshot names it by
// the hash of that very file, stripped or not.
func TestSHA256MatchesGoBuild(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	for ldflags, o := range map[string]Options{"": {Packages: []string{"./cmd"}, Tests: []string{"./t"}}, "-s -w": {LdFlags: "-s -w"}} {
		s := p.take(o)
		for name, args := range map[string][]string{cmdProg: {"build", "./cmd"}, "example.com/probe/t.test": {"test", "./t", "-c"}} {
			program := s.Programs[name]
			if program == nil {
				continue
			}
			bin := filepath.Join(t.TempDir(), "program")
			flags := []string{args[0]}
			flags = append(flags, args[2:]...)
			cmd := exec.Command("go", append(flags, "-trimpath", "-buildvcs=false", "-ldflags="+ldflags, "-o", bin, args[1])...)
			cmd.Dir = p.dir
			out, err := cmd.CombinedOutput()
			must(t, wrap(err, out))
			b, err := os.ReadFile(bin)
			must(t, err)
			sum := sha256.Sum256(b)
			if got := hex.EncodeToString(sum[:]); program.SHA256 != got {
				t.Errorf("%s with %q: SHA256 %s, go builds %s", name, ldflags, program.SHA256, got)
			}
		}
	}
}

// built is the text id of the program that go build makes: it shows a change of functions.
func (p *project) built() string {
	p.t.Helper()
	bin := filepath.Join(p.t.TempDir(), "cmd")
	cmd := exec.Command("go", "build", "-trimpath", "-buildvcs=false", "-o", bin, "./cmd")
	cmd.Dir = p.dir
	out, err := cmd.CombinedOutput()
	must(p.t, wrap(err, out))
	id, err := textid.Of(bin)
	must(p.t, err)
	return id
}

// A constant changes no name and no size of any function, and it is another program.
func TestSHA256TellsVersionsApart(t *testing.T) {
	t.Parallel()
	a := newProject(t).take(Options{}).Programs[cmdProg]
	b := newProject(t, edit{mainGo, "n*3 + 1", "n*3 + 2"}).take(Options{}).Programs[cmdProg]
	if a.SHA256 == "" || a.SHA256 == b.SHA256 {
		t.Errorf("SHA256 %q and %q", a.SHA256, b.SHA256)
	}
}

func TestTestBinary(t *testing.T) {
	t.Parallel()
	const prog = "example.com/probe/t.test"
	tests := Options{Tests: []string{"./t"}}
	for _, v := range []variant{
		{name: "new TestMain", edits: appendTo("t/t_test.go", "t.Fatal(\"no\")\n\t}\n}\n", "\n//go:noinline\nfunc TestMain(m *testing.M) { m.Run() }\n"), want: []string{
			"added func example.com/probe/t.TestMain", "code func main.main"}},
		{name: "new test", edits: appendTo("t/t_test.go", "t.Fatal(\"no\")\n\t}\n}\n", "\nfunc TestTwo(t *testing.T) { t.Log(F()) }\n"), want: []string{
			"added data example.com/probe/t.TestTwo·f", "added func example.com/probe/t.TestTwo", "code testlist main.tests"}},
		{name: "an example may print in any order", base: []edit{{"t/ex_test.go", "", "package t\n\nimport \"fmt\"\n\nfunc Example() {\n\tfmt.Println(1)\n\tfmt.Println(2)\n\t// Unordered output:\n\t// 2\n\t// 1\n}\n"}},
			edits: change("t/ex_test.go", "Unordered output", "Output"), want: []string{"code data main.examples"}},
	} {
		t.Run(v.name, func(t *testing.T) {
			t.Parallel()
			got := differences(t, v, tests)
			// Library code and data come and go with any test. Only the project's own code, the
			// generated main and the lists matter here.
			got = slices.DeleteFunc(got, func(s string) bool {
				return !(strings.Contains(s, "example.com/") || strings.HasPrefix(s, "code func main.") || strings.Contains(s, " testlist ") || strings.HasSuffix(s, " main.examples"))
			})
			check(t, got, v.want)
		})
	}
	if p := newProject(t).take(tests).Programs[prog]; p == nil || p.Symbols["main.tests<0>"][0].Kind != objects.TestList {
		t.Error("main.tests is not a test list")
	}
}

// profile is a CPU profile in pprof's format saying that main.main calls lib.Big, hot, at the
// given line offset from the start of main.
func profile(offset int) []byte {
	var msg func(fields ...any) []byte
	msg = func(fields ...any) []byte {
		var b []byte
		for i := 0; i < len(fields); i += 2 {
			num := uint64(fields[i].(int))
			switch v := fields[i+1].(type) {
			case int:
				b = binary.AppendUvarint(binary.AppendUvarint(b, num<<3), uint64(v))
			case []byte:
				b = append(binary.AppendUvarint(binary.AppendUvarint(b, num<<3|2), uint64(len(v))), v...)
			}
		}
		return b
	}
	var b []byte
	b = append(b, msg(1, msg(1, 1, 2, 2))...)          // sample type: samples/count
	b = append(b, msg(2, msg(1, 1, 1, 2, 2, 1000))...) // sample: location 1 called from 2
	// A call is hot if it is above the weakest of the hot ones, so there must be a weaker one.
	b = append(b, msg(2, msg(1, 3, 1, 2, 2, 500))...)
	for i, line := range []int{3, 100 + offset, 3} {
		id, function := i+1, []int{1, 2, 3}[i]
		b = append(b, msg(4, msg(1, id, 4, msg(1, function, 2, line)))...)
	}
	b = append(b, msg(5, msg(1, 3, 2, 5, 5, 1))...)
	b = append(b, msg(5, msg(1, 1, 2, 3, 5, 1))...)
	b = append(b, msg(5, msg(1, 2, 2, 4, 5, 100))...)
	for _, s := range []string{"", "samples", "count", "example.com/probe/lib.Big", "main.main", "example.com/probe/lib.Other"} {
		b = append(b, msg(6, []byte(s))...)
	}
	return b
}

// The build cache starts empty here: go list alone then compiles without the profile.
func TestProfileGuidedBuild(t *testing.T) {
	t.Setenv("GOCACHE", t.TempDir())
	a := newProject(t)
	src, err := os.ReadFile(filepath.Join(a.dir, mainGo))
	must(t, err)
	var start, call int
	for i, l := range strings.Split(string(src), "\n") {
		if strings.HasPrefix(l, "func main()") {
			start = i
		}
		if strings.Contains(l, "lib.Big(") {
			call = i
		}
	}
	b := newProject(t, edit{"cmd/default.pgo", "", string(profile(call - start))})
	// What go build makes is the judge: without a real change there is nothing to find.
	// It comes last: it fills go's build cache, and a snapshot must be right without that.
	d := describe(objects.Compare(a.take(Options{}).Programs[cmdProg], b.take(Options{}).Programs[cmdProg]))
	if a.built() == b.built() {
		t.Fatal("the profile does not change the program that go build makes, so this test proves nothing")
	}
	if !slices.Contains(d, "code func main.main") {
		t.Errorf("the profile changed main.main, but the differences are %q", d)
	}
}

// Twenty snapshots of one source, in two folders, half with cached tables, must be equal.
func TestTwentyRunsAreEqual(t *testing.T) {
	projects := []*project{newProject(t), newProject(t)}
	var first []byte
	for i := range 20 {
		p := projects[i%2]
		o := Options{Dir: p.dir, Packages: []string{"./cmd"}, CacheDir: p.cache}
		if i%4 < 2 {
			o.CacheDir = ""
		}
		s, err := Take(o)
		must(t, err)
		s.Root, s.Commit = "", "" // the two folders differ in these
		got, err := json.Marshal(s)
		must(t, err)
		if first == nil {
			first = got
		} else if !bytes.Equal(first, got) {
			t.Fatalf("run %d differs from run 0", i)
		}
	}
}

func TestSaveAndLoad(t *testing.T) {
	t.Parallel()
	s := newProject(t).take(Options{Env: []string{"A=1"}})
	file := filepath.Join(t.TempDir(), "a.snap")
	must(t, s.Save(file))
	got, err := Load(file)
	must(t, err)
	want, _ := json.Marshal(s)
	have, _ := json.Marshal(got)
	if !bytes.Equal(want, have) {
		t.Error("a loaded snapshot differs from the saved one")
	}
	b, err := os.ReadFile(file)
	must(t, err)
	for _, cut := range []int{0, 5, 20, len(b) / 2, len(b) - 1} {
		must(t, os.WriteFile(file, b[:cut], 0o644))
		if _, err := Load(file); err == nil {
			t.Errorf("a snapshot cut to %d bytes loaded", cut)
		}
	}
}

func TestTree(t *testing.T) {
	t.Parallel()
	p := newProject(t,
		edit{".gitignore", "", "ignored.txt\ncmd/files/\n"},
		edit{"ignored.txt", "", "x"})
	must(t, os.Symlink("nowhere", filepath.Join(p.dir, "link")))
	s := p.take(Options{})
	if _, ok := s.Tree["ignored.txt"]; ok {
		t.Error("an ignored file is in the tree")
	}
	if s.Tree["cmd/files/a.txt"].Hash == "" {
		t.Error("an ignored file that is embedded is not in the tree")
	}
	if e := s.Tree["link"]; e.Type != "link" || e.Target != "nowhere" {
		t.Errorf("link: %+v", e)
	}
	if !slices.Contains(s.Tree["."].Names, "ignored.txt") || slices.Contains(s.Tree["."].Names, ".git") {
		t.Errorf("names of the root folder: %v", s.Tree["."].Names)
	}
	want := []string{"cmd/files/a.txt", "cmd/main.go", "go.mod", "go.sum"}
	for _, f := range want {
		if !slices.Contains(s.Compiled[cmdProg], f) {
			t.Errorf("compiled files lack %s: %v", f, s.Compiled[cmdProg])
		}
	}
}

// The older toolchain has other builtin numbers and flags.
func TestGo126(t *testing.T) {
	old := filepath.Join(userModCache, "golang.org", "toolchain@v0.0.1-go1.26.12."+runtime.GOOS+"-"+runtime.GOARCH, "bin")
	if !exists(old) {
		t.Skip("the go1.26.12 toolchain is not downloaded")
	}
	// A string comparison calls runtime.memequal, whose number differs between the versions.
	compare := edit{"cmd/eq.go", "", "package main\n\nimport \"os\"\n\nfunc init() { println(os.Args[0] == os.Args[len(os.Args)-1]) }\n"}
	a := newProject(t, compare)
	b := newProject(t, compare, edit{mainGo, "n*3 + 1", "n*3 + 2"})
	take := func(p *project) *objects.Program {
		tk := Options{Dir: p.dir, Packages: []string{"./cmd"}, CacheDir: p.cache}
		file := filepath.Join(t.TempDir(), "s")
		// GOTOOLCHAIN must reach the go command only, so the snapshot is taken by a copy of
		// this test program with its own environment.
		cmd := exec.Command(os.Args[0], "-test.run=^TestHelperTake$")
		cmd.Env = append(os.Environ(), "GOROOT=", "GOTOOLCHAIN=local", "PATH="+old+string(os.PathListSeparator)+os.Getenv("PATH"), "SNAP_DIR="+tk.Dir, "SNAP_OUT="+file)
		out, err := cmd.CombinedOutput()
		must(t, wrap(err, out))
		s, err := Load(file)
		must(t, err)
		return s.Programs[cmdProg]
	}
	x, y := take(a), take(b)
	if !strings.HasPrefix(x.GoVersion, "go1.26") {
		t.Fatalf("built with %s", x.GoVersion)
	}
	check(t, describe(objects.Compare(x, y)), []string{"code func main.probeUsed"})
	// Runtime functions are referenced by number. The wrong table of numbers would name others.
	if got := x.Callers("runtime.memequal"); !slices.Contains(got, "main.init.0") && !slices.Contains(got, "main.init.1") {
		t.Errorf("an init of main compares strings, but the callers of memequal are %v", got)
	}
}

// TestHelperTake is TestGo126's other half.
func TestHelperTake(t *testing.T) {
	dir := os.Getenv("SNAP_DIR")
	if dir == "" {
		return
	}
	s, err := Take(Options{Dir: dir, Packages: []string{"./cmd"}})
	must(t, err)
	must(t, s.Save(os.Getenv("SNAP_OUT")))
}

// A fact about the test machine is part of how the version was built and run: another value,
// or a fact that only one side has, is a difference.
func TestFacts(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	a := p.take(Options{Facts: []string{"kubernetes=v1.37.3"}})
	b := p.take(Options{Facts: []string{"kubernetes=v1.36.1"}})
	none := p.take(Options{})
	if got := Compare(a, a).Build; len(got) != 0 {
		t.Errorf("the same fact differs: %v", got)
	}
	for name, other := range map[string]*Snapshot{"other value": b, "missing": none} {
		if got := Compare(a, other).Build; !slices.Equal(got, []string{"kubernetes"}) {
			t.Errorf("%s: Build differs in %v, want kubernetes", name, got)
		}
	}
	for _, bad := range []string{"kubernetes", "kubernetes=", "ldflags=x"} {
		if _, err := Take(Options{Dir: p.dir, Packages: []string{cmdProg}, Facts: []string{bad}}); err == nil {
			t.Errorf("fact %q was accepted", bad)
		}
	}
}
