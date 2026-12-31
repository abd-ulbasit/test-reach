package snap

// A tiny project that tests can edit, with a second module served from a folder.

import (
	"archive/zip"
	"encoding/base64"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"testreach/internal/objects"
)

// Two arm64 ELF objects that differ in one byte of a note section: C code as the linker sees it.
const syso = "f0VMRgIBAQAAAAAAAAAAAAEAtwABAAAAAAAAAAAAAAAAAAAAAAAAAKgAAAAAAAAAAAAAAEAAAAAAAEAABQABAAEAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAFwAAAAAAAwAAAAAAAAAAAAAAAAAAAAAAAC50ZXh0AC5ub3RlLnJlYWNodGVzdAAkZAAuc3RydGFiAC5zeW10YWIAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAABoAAAADAAAAAAAAAAAAAAAAAAAAAAAAAHgAAAAAAAAAKgAAAAAAAAAAAAAAAAAAAAEAAAAAAAAAAAAAAAAAAAABAAAAAQAAAAYAAAAAAAAAAAAAAAAAAABAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAEAAAAAAAAAAAAAAAAAAAABwAAAAEAAAAAAAAAAAAAAAAAAAAAAAAAQAAAAAAAAAABAAAAAAAAAAAAAAAAAAAAAQAAAAAAAAAAAAAAAAAAACIAAAACAAAAAAAAAAAAAAAAAAAAAAAAAEgAAAAAAAAAMAAAAAAAAAABAAAAAgAAAAgAAAAAAAAAGAAAAAAAAAA="

type edit struct{ file, old, new string }

type project struct {
	t     testing.TB
	dir   string
	cache string
	env   []string
}

// failer lets the set-up use the same helpers as the tests.
type failer struct{ testing.TB }

func (failer) Helper()        {}
func (failer) Fatal(a ...any) { panic(fmt.Sprint(a...)) }

func must(t testing.TB, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func write(t testing.TB, file, content string) {
	t.Helper()
	must(t, os.MkdirAll(filepath.Dir(file), 0o755))
	must(t, os.WriteFile(file, []byte(content), 0o644))
}

// proxy writes the second module in three versions: v1.0.1 has the code of v1.0.0, v1.1.0 does not.
func proxy(dir string) {
	t := failer{}
	for version, value := range map[string]string{"v1.0.0": "1", "v1.0.1": "1", "v1.1.0": "2"} {
		at := filepath.Join(dir, "example.com", "dep", "@v")
		mod := "module example.com/dep\n\ngo 1.26\n"
		write(t, filepath.Join(at, version+".mod"), mod)
		write(t, filepath.Join(at, version+".info"), `{"Version":"`+version+`"}`)
		f, err := os.Create(filepath.Join(at, version+".zip"))
		must(t, err)
		z := zip.NewWriter(f)
		for name, content := range map[string]string{
			"go.mod": mod,
			"dep.go": "// Package dep is a library.\npackage dep\n\n// Value is a value.\n//\n//go:noinline\nfunc Value() int { return " + value + " }\n",
		} {
			w, err := z.Create("example.com/dep@" + version + "/" + name)
			must(t, err)
			_, err = w.Write([]byte(content))
			must(t, err)
		}
		must(t, z.Close())
		must(t, f.Close())
	}
}

// shared is one proxy, module cache and table cache for all tests of a run.
var shared string

// userModCache is where the machine's downloaded toolchains are, read before the tests
// point GOMODCACHE elsewhere.
var userModCache string

// TestMain sets the environment once for the whole run, so tests can run side by side.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "snaptest")
	if err != nil {
		panic(err)
	}
	shared = dir
	out, err := exec.Command("go", "env", "GOMODCACHE").Output()
	if err != nil {
		panic(err)
	}
	userModCache = strings.TrimSpace(string(out))
	for k, v := range map[string]string{
		"GOOS": "linux", "GOARCH": "arm64", "CGO_ENABLED": "0", "GOWORK": "off",
		"GOPROXY": "file://" + filepath.ToSlash(filepath.Join(shared, "proxy")), "GOSUMDB": "off", "GOPRIVATE": "", "GONOSUMDB": "",
		"GOMODCACHE": filepath.Join(shared, "modcache"), "GOFLAGS": "-mod=mod -modcacherw -p=3",
	} {
		os.Setenv(k, v)
	}
	proxy(filepath.Join(shared, "proxy"))
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

// newProject copies the base project into a new git repository and applies edits. An edit
// with an empty old text writes the whole file.
func newProject(t testing.TB, edits ...edit) *project {
	t.Helper()
	p := &project{t: t, dir: t.TempDir(), cache: filepath.Join(shared, "tables")}
	must(t, filepath.WalkDir("testdata/probe", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel("testdata/probe", path)
		if err != nil {
			return err
		}
		write(t, filepath.Join(p.dir, rel), string(b))
		return nil
	}))
	for _, e := range edits {
		p.edit(e)
	}
	for _, args := range [][]string{{"init", "-q"}, {"-c", "user.name=t", "-c", "user.email=t@t", "commit", "-qm", "a", "--allow-empty"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = p.dir
		out, err := cmd.CombinedOutput()
		must(t, wrap(err, out))
	}
	return p
}

func wrap(err error, out []byte) error {
	if err != nil {
		return fmt.Errorf("%w: %s", err, out)
	}
	return nil
}

func (p *project) edit(e edit) {
	p.t.Helper()
	file := filepath.Join(p.dir, e.file)
	content := e.new
	if strings.HasSuffix(e.file, ".syso") {
		b, err := base64.StdEncoding.DecodeString(syso)
		must(p.t, err)
		if e.new == "changed" {
			b[0x40] ^= 1 // inside the note section
		}
		content = string(b)
	}
	if e.old != "" {
		b, err := os.ReadFile(file)
		must(p.t, err)
		if !strings.Contains(string(b), e.old) {
			p.t.Fatalf("%s does not contain %q", e.file, e.old)
		}
		content = strings.Replace(string(b), e.old, e.new, 1)
	}
	write(p.t, file, content)
}

func (p *project) take(o Options) *Snapshot {
	p.t.Helper()
	o.Dir, o.CacheDir = p.dir, p.cache
	if o.Packages == nil && o.Tests == nil {
		o.Packages = []string{"./cmd"}
	}
	s, err := Take(o)
	must(p.t, err)
	return s
}

// describe turns a Diff into lines, so a test can say exactly what it expects. Names that
// carry a content hash are shortened.
func describe(d *objects.Diff) []string {
	var out []string
	for _, c := range d.Changed {
		name := c.Name
		if i := strings.Index(name, "·"); strings.HasPrefix(name, "gclocals") && i >= 0 {
			name = "gclocals"
		}
		out = append(out, c.How.String()+" "+kindNames[c.Kind]+" "+name)
	}
	for what, is := range map[string]bool{"init-order": d.InitOrder, "godebug": d.GoDebug, "go-version": d.GoVersion, "modules": d.Modules} {
		if is {
			out = append(out, what)
		}
	}
	for _, v := range d.LinkVars {
		out = append(out, "-X "+v)
	}
	for _, v := range d.Unexplained {
		out = append(out, "unexplained "+v)
	}
	slices.Sort(out)
	return slices.Compact(out)
}
