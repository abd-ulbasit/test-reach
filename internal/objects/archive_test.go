package objects

import (
	"bytes"
	"errors"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// realArchive compiles a small package with Go code and an assembly file.
func realArchive(t testing.TB) []byte {
	t.Helper()
	dir := t.TempDir()
	for name, content := range map[string]string{
		"go.mod": "module p\n\ngo 1.26\n",
		"p.go":   "package p\n\nimport _ \"unsafe\"\n\nvar V = []string{\"a\"}\n\nfunc Add(a, b int) int\n\nfunc F(n int) any { return Add(n, len(V)) }\n",
		"a.s":    "#include \"textflag.h\"\nTEXT ·Add(SB), NOSPLIT, $0-24\n\tMOVD a+0(FP), R0\n\tMOVD R0, ret+16(FP)\n\tRET\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command("go", "list", "-trimpath", "-export", "-f", "{{.Export}}", ".")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOOS=linux", "GOARCH=arm64", "CGO_ENABLED=0", "GOWORK=off", "GOFLAGS=")
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(strings.TrimSpace(string(out)))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// read is the whole path from archive bytes to a table.
func read(b []byte) (*table, error) {
	a, err := parseArchive(b)
	if err != nil {
		return nil, err
	}
	return newTable(a, "p")
}

func TestReadArchive(t *testing.T) {
	b := realArchive(t)
	first, err := read(b)
	if err != nil {
		t.Fatal(err)
	}
	keys := map[string]bool{}
	for _, s := range first.Syms {
		keys[s.Key] = true
	}
	// The body in assembly and the wrapper the compiler made share a name; both are kept.
	for _, k := range []string{"p.Add<0>", "p.Add<1>", "p.F<1>", "p.V<0>"} {
		if !keys[k] {
			t.Errorf("no symbol %s", k)
		}
	}
	for range 20 {
		again, err := read(b)
		if err != nil || !reflect.DeepEqual(first, again) {
			t.Fatal("the same bytes gave another table", err)
		}
	}
}

func TestDamagedArchive(t *testing.T) {
	b := realArchive(t)
	a, err := parseArchive(b)
	if err != nil {
		t.Fatal(err)
	}
	// A cut at the end of a member leaves a well-formed, shorter archive, whose hash differs.
	// Every other cut, and every cut before the first object ends, must be refused.
	boundaries := 0
	for n := 0; n < len(b); n += 7 {
		if _, err := parseArchive(b[:n]); err == nil {
			boundaries++
		}
	}
	if boundaries > len(a.objects) {
		t.Errorf("%d cut archives were read", boundaries)
	}
	if _, err := parseArchive(append(bytes.Clone(b), 0, 0)); err == nil {
		t.Error("bytes after the last member were accepted")
	}
	other := bytes.ReplaceAll(b, []byte(a.goVersion), []byte("go1.99.0"+strings.Repeat(" ", len(a.goVersion)-8)))
	if _, err := parseArchive(other); err == nil || !strings.Contains(err.Error(), "only go1.26 and go1.27") {
		t.Errorf("unknown Go version: %v", err)
	}
	// Bytes after the last block of an object are not explained by anything.
	obj := a.objects[0].obj.b
	if _, err := parseObject(append(bytes.Clone(obj), 1)); !errors.Is(err, errDamaged) {
		t.Errorf("trailing bytes in an object: %v", err)
	}
}

func TestForeignMember(t *testing.T) {
	b := realArchive(t)
	member := "syso.o          0           0     0     644     4         `\n\x7fELF"
	a, err := parseArchive(append(bytes.Clone(b), member...))
	if err != nil {
		t.Fatal(err)
	}
	if len(a.foreign) != 1 || a.foreign[0].Name != "syso.o" {
		t.Errorf("foreign members: %+v", a.foreign)
	}
}

func FuzzReadArchive(f *testing.F) {
	b := realArchive(f)
	f.Add(b)
	f.Add(b[:len(b)/2])
	f.Fuzz(func(t *testing.T, b []byte) {
		tab, err := read(b)
		if err == nil && (tab == nil || tab.GoVersion == "") {
			t.Fatal("no error and no table")
		}
	})
}

func TestDamagedCacheIsReadAgain(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "p.a")
	if err := os.WriteFile(file, realArchive(t), 0o644); err != nil {
		t.Fatal(err)
	}
	cache := filepath.Join(dir, "cache")
	want, err := readTable(file, "p", cache)
	if err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(cache)
	if err != nil || len(entries) != 1 {
		t.Fatal(entries, err)
	}
	cached := filepath.Join(cache, entries[0].Name())
	b, err := os.ReadFile(cached)
	if err != nil {
		t.Fatal(err)
	}
	b[len(b)/2] ^= 1
	if err := os.WriteFile(cached, b, 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := readTable(file, "p", cache)
	if err != nil || len(got.Syms) != len(want.Syms) || got.Syms[0].Code.Sum != want.Syms[0].Code.Sum {
		t.Fatal("a damaged cache file changed the answer", err)
	}
}

// The fuzz test runs only when asked for. This gives every run some thousands of damaged files.
func TestRandomDamage(t *testing.T) {
	b := realArchive(t)
	const seed = 1
	r := rand.New(rand.NewPCG(seed, seed))
	refused := 0
	for range 20000 {
		c := bytes.Clone(b)
		for range 1 + r.IntN(4) {
			c[r.IntN(len(c))] ^= 1 << r.IntN(8)
		}
		tab, err := read(c)
		if err != nil {
			refused++
		} else if len(tab.GoVersion) == 0 {
			t.Fatalf("seed %d: no error and no table", seed)
		}
	}
	if refused == 0 {
		t.Errorf("seed %d: no damaged file was refused", seed)
	}
}
