package snap

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// A comment that moves no line gives another file, by its build ids, and the same body.
func TestBodyLeavesOutBuildIDs(t *testing.T) {
	t.Parallel()
	o := Options{Packages: []string{"./cmd"}, Tests: []string{"./t"}}
	base := newProject(t).take(o)
	comment := newProject(t,
		edit{mainGo, `var probeS = "hello"`, `var probeS = "hello" // said`},
		edit{"lib/lib.go", "return b\n", "return b // or this\n"},
		edit{"t/t.go", "return 1 }", "return 1 } // one"}).take(o)
	constant := newProject(t, edit{mainGo, "n*3 + 1", "n*3 + 2"}, edit{"t/t.go", "return 1 }", "return 2 }"}).take(o)
	for name, a := range base.Programs {
		b, c := comment.Programs[name], constant.Programs[name]
		// The go command names a program after the content of its packages and the sources of
		// its main package only. So a comment changes the file of cmd, and not that of a test
		// binary whose own sources are untouched.
		if a.Body == "" || name == cmdProg && a.SHA256 == b.SHA256 {
			t.Errorf("%s: body %q; a comment left the file as it was: %v", name, a.Body, a.SHA256 == b.SHA256)
		}
		if a.Body != b.Body {
			t.Errorf("%s: a comment changed more than the build ids", name)
		}
		if a.Body == c.Body {
			t.Errorf("%s: a changed constant left the body as it was", name)
		}
	}
	if len(base.Programs) != 2 {
		t.Fatalf("programs: %d", len(base.Programs))
	}
}

// Values that no instruction holds are part of the body too.
func TestBodyHoldsData(t *testing.T) {
	t.Parallel()
	o := Options{Packages: []string{"./cmd"}}
	base := newProject(t).take(o).Programs[cmdProg]
	for name, e := range map[string]edit{
		"a variable": {mainGo, "var swapA = 11", "var swapA = 12"},
		"a string":   {"cmd/files/a.txt", "one", "onf"},
	} {
		if got := newProject(t, e).take(o).Programs[cmdProg]; got.Body == base.Body {
			t.Errorf("%s alone changed, and the body did not", name)
		}
	}
}

func TestWholeEnvironment(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	file := filepath.Join(t.TempDir(), "env")
	take := func(content string, env ...string) (*Snapshot, error) {
		write(t, file, content)
		return Take(Options{Dir: p.dir, Packages: []string{"./cmd"}, CacheDir: p.cache, EnvFile: file, Env: env})
	}
	a, err := take("A=1\nB=x=y\nEMPTY=\n", "C=3")
	must(t, err)
	b, err := take("A=2\nB=x=y\n", "C=3")
	must(t, err)
	if !a.EnvWhole || len(a.Env) != 4 || a.Env["A"] == "1" || len(a.Env["EMPTY"]) != 64 {
		t.Errorf("whole %v, %v", a.EnvWhole, a.Env)
	}
	part := p.take(Options{Env: []string{"A=1", "B=x=y", "EMPTY=", "C=3"}})
	if part.EnvWhole || !slices.Equal(Compare(a, part).Env, nil) || !Compare(a, part).EnvWhole {
		t.Errorf("without a file: whole %v, report %+v", part.EnvWhole, Compare(a, part))
	}
	if r := Compare(a, b); !slices.Equal(r.Env, []string{"A", "EMPTY"}) || r.EnvWhole {
		t.Errorf("environment %v, whole %v", r.Env, r.EnvWhole)
	}
	for content, env := range map[string][]string{
		"A=1\nnonsense\n": nil, "=1\n": nil, "A=1\n\nB=2\n": nil, "A=1\nA=1\n": nil, "A=1\n": {"A=1"},
	} {
		if _, err := take(content, env...); err == nil || !strings.Contains(err.Error(), "environment") {
			t.Errorf("file %q with %q: %v", content, env, err)
		}
	}
	if _, err := Take(Options{Dir: p.dir, Packages: []string{"./cmd"}, EnvFile: file + ".missing"}); err == nil {
		t.Error("a missing environment file was read")
	}
}
