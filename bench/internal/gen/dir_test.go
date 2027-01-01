package gen

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// A module under a folder of the tree, with a library next to it, as the Argo CD study has its
// checkout and its module cache.
func TestDirAndLibraryOutsideIt(t *testing.T) {
	root := t.TempDir()
	write := func(rel, text string) {
		path := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("app/go.mod", "module app\n\ngo 1.24\n\nrequire lib v0.0.0\n\nreplace lib => ../cache/lib\n")
	write("app/main.go", "package main\n\nimport \"lib\"\n\nfunc main() { println(lib.Add(1, 2), used()) }\n\nfunc used() int { return 3 }\n\nfunc idle() int { return 4 }\n")
	write("app/testdata/a.txt", "one 1\ntwo 2\n")
	write("cache/lib/go.mod", "module lib\n\ngo 1.24\n")
	write("cache/lib/lib.go", "package lib\n\nfunc Add(a, b int) int { return a + b }\n\nfunc Idle(a int) int { return a - 1 }\n")
	write("cache/other.txt", "not part of the project\n")
	write("app/testdata/unused/b.txt", "three 3\n")
	for link, target := range map[string]string{"app/testdata/to-a": "a.txt", "app/testdata/to-b": "unused/b.txt"} {
		if err := os.Symlink(target, filepath.Join(root, link)); err != nil {
			t.Fatal(err)
		}
	}
	cfg := Config{Project: "p", Tree: root, Dir: "app", Patterns: []string{"./..."}, Seed: 3, OnlyUsed: true}
	cfg.Usage.Funcs = []string{"main.used", "lib.Add"}
	cfg.Usage.Files = []string{"app/testdata/a.txt"}
	list, _, err := Generate(cfg, 60)
	if err != nil {
		t.Fatal(err)
	}
	var places []string
	for _, c := range list {
		for _, e := range c.Edits {
			places = append(places, e.Path)
		}
		if c.Kind == "function body" && (strings.HasPrefix(c.Desc, "Idle:") || strings.HasPrefix(c.Desc, "idle:")) {
			t.Errorf("a function that no test entered was changed: %s", c.Desc)
		}
	}
	for _, want := range []string{"app/main.go", "cache/lib/lib.go", "app/testdata/a.txt"} {
		if !slices.Contains(places, want) {
			t.Errorf("no change in %s: %v", want, places)
		}
	}
	if slices.Contains(places, "app/testdata/to-b") || !slices.Contains(places, "app/testdata/to-a") {
		t.Errorf("only the link to a file that was read may be pointed elsewhere: %v", places)
	}
	if slices.Contains(places, "cache/other.txt") {
		t.Error("a file outside Dir was taken as data")
	}
}
