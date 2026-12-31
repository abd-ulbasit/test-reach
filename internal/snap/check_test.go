package snap

// The checks that make Take give no snapshot rather than a wrong one.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"testreach/internal/objects"
)

var later = time.Now().Add(time.Hour)

func TestEditWhileCompiling(t *testing.T) {
	t.Parallel()
	ignore := edit{".gitignore", "", "cmd/files/\n"}
	for name, c := range map[string]struct {
		file, content string
	}{
		"a source file":                 {"lib/lib.go", "package lib\n"},
		"a new file":                    {"new.txt", "x\n"},
		"an ignored file that is built": {"cmd/files/a.txt", "other\n"},
		"a file put back as it was":     {"go.mod", ""},
	} {
		p := newProject(t, ignore)
		o := Options{Dir: p.dir, Packages: []string{"./cmd"}, CacheDir: p.cache}
		o.compiled = func() {
			file := filepath.Join(p.dir, c.file)
			content := c.content
			if content == "" {
				b, err := os.ReadFile(file)
				must(t, err)
				content = string(b)
				must(t, os.Chtimes(file, later, later))
			}
			write(t, file, content)
		}
		if _, err := Take(o); err == nil || !strings.Contains(err.Error(), "changed while") {
			t.Errorf("%s edited while compiling: %v", name, err)
		}
	}
}

// The archive of the main package must be the one inside the program.
func TestSameBuild(t *testing.T) {
	if err := sameBuild("x/action/content/y", "p", "action/content"); err != nil {
		t.Error(err)
	}
	for _, id := range []string{"x/action/other/y", "x/other/content/y", "action/content", "", "x/action/content/y/z"} {
		if err := sameBuild(id, "p", "action/content"); err == nil || !strings.Contains(err.Error(), "action/content") {
			t.Errorf("program %q: %v", id, err)
		}
	}
	if err := sameBuild("x///y", "p", ""); err == nil {
		t.Error("two missing ids were taken as equal")
	}
}

// The program gets its build id from -buildid, and nothing then says what is inside it.
func TestBuildIDInLinkerFlags(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	_, err := Take(Options{Dir: p.dir, Packages: []string{"./cmd"}, CacheDir: p.cache, LdFlags: "-buildid=mine"})
	if err == nil || !strings.Contains(err.Error(), "-buildid in the linker flags is not supported") {
		t.Errorf("-buildid in the linker flags: %v", err)
	}
}

// An archive that go list does not name would not be described.
func TestLoadRefusesUnnamedArchive(t *testing.T) {
	root := &listPackage{ImportPath: "p", Deps: []string{"a", "unsafe"}}
	what := target{root: root, byPath: map[string]*listPackage{"a": {ImportPath: "a"}}}
	err := (&taker{}).load(nil, what, map[string]string{"p": "p.a", "a": "a.a", "extra": "extra.a"}, objects.Input{})
	if err == nil || !strings.Contains(err.Error(), "linked 3 archives, go list names 2") {
		t.Errorf("an archive too many: %v", err)
	}
}

func TestParseImportcfg(t *testing.T) {
	got, err := parseImportcfg("packagefile a=/x=y\nmodinfo \"path\\n\"\npackagefile b/c=/z\n")
	if err != nil || len(got) != 2 || got["a"] != "/x=y" || got["b/c"] != "/z" {
		t.Errorf("%v %v", got, err)
	}
	for _, bad := range []string{"packageshlib a=/x", "packagefile a", "packagefile a=", "packagefile a=/x\npackagefile a=/y", "importmap a=b"} {
		if _, err := parseImportcfg(bad); err == nil {
			t.Errorf("%q was read", bad)
		}
	}
}
