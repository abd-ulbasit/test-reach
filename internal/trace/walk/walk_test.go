package walk

import (
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func setup(t *testing.T) string {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	must := func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.MkdirAll(filepath.Join(dir, "a/b"), 0o755))
	must(os.WriteFile(filepath.Join(dir, "a/b/f"), []byte("x"), 0o644))
	must(os.Symlink("a", filepath.Join(dir, "rel")))
	must(os.Symlink(filepath.Join(dir, "rel/b"), filepath.Join(dir, "abs")))
	must(os.Symlink("gone", filepath.Join(dir, "dangling")))
	return dir
}

func TestWalk(t *testing.T) {
	d := setup(t)
	r, err := Walk("", d+"/abs/f", "", true)
	if err != nil || r.Real != d+"/a/b/f" || r.Missing || len(r.Links) != 2 {
		t.Fatalf("%+v %v", r, err)
	}
	r, _ = Walk("", d+"/rel/b/../b/f", "", true)
	if r.Real != d+"/a/b/f" || len(r.Links) != 1 {
		t.Fatalf("dots: %+v", r)
	}
	r, _ = Walk("", d+"/dangling", "", true)
	if !r.Missing || r.Real != d+"/gone" || len(r.Links) != 1 {
		t.Fatalf("dangling: %+v", r)
	}
	r, _ = Walk("", d+"/dangling", "", false)
	if r.Missing || r.Real != d+"/dangling" || len(r.Links) != 0 {
		t.Fatalf("nofollow: %+v", r)
	}
	r, _ = Walk("", d+"/a/b/f/x", "", true)
	if !r.Missing {
		t.Fatalf("file used as folder: %+v", r)
	}
}

func FuzzWalk(f *testing.F) {
	f.Add("abs/f")
	f.Add("../dangling/./x//")
	f.Fuzz(func(t *testing.T, name string) {
		if strings.Contains(name, "\x00") || len(name) > 200 || rand.Int() < 0 {
			return
		}
		d := setup(t)
		r, err := Walk("", d+"/"+name, "", true)
		if err == nil && !filepath.IsAbs(r.Real) {
			t.Fatalf("%q: %+v", name, r)
		}
	})
}
