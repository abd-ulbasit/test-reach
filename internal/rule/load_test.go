package rule

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"testreach/internal/record"
)

func save(t *testing.T, dir, name string, r *record.Record) {
	t.Helper()
	f, err := os.Create(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := r.Write(f); err != nil {
		t.Fatal(err)
	}
}

func TestLoadRecords(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	save(t, a, "0000.json", &record.Record{Name: "one"})
	save(t, a, "0001.json", &record.Record{Name: "two", Seq: 1})
	save(t, b, "0000.json", &record.Record{Name: "three"})
	if err := os.WriteFile(filepath.Join(a, "notes.txt"), []byte("not a record"), 0o644); err != nil {
		t.Fatal(err)
	}
	recs, err := LoadRecords([]string{a, b})
	if err != nil {
		t.Fatal(err)
	}
	names := ""
	for _, r := range recs {
		names += r.Name + " "
	}
	if names != "one two three " {
		t.Errorf("got the records %q", names)
	}
}

// Names are kept once in memory. That must not change or move any.
func TestLoadKeepsEveryName(t *testing.T) {
	want := &record.Record{Name: "one", Procs: []record.Proc{
		{Hit: []string{"a", "b"}, Live: []string{"b", "c"}, Lines: []string{"d", "a"}, Types: []string{"e", "a"},
			Files: []record.File{{Path: "/p", Real: "/r", SHA256: "1"}, {Path: "/r", Real: "/p", SHA256: "2"}}},
		{Hit: []string{"c", "a"}, Files: []record.File{{Path: "/r", Real: "/r"}}},
	}}
	dir := t.TempDir()
	save(t, dir, "0000.json", want)
	for range 2 {
		recs, err := LoadRecords([]string{dir, dir})
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range recs {
			if fmt.Sprint(r.Procs) != fmt.Sprint(want.Procs) {
				t.Errorf("got %+v\nwant %+v", r.Procs, want.Procs)
			}
		}
	}
}

// Every way in which a recording can be broken must end in an error, because a record that is
// left out makes tests look as if they used less than they did.
func TestLoadBrokenRecords(t *testing.T) {
	for name, breakIt := range map[string]func(dir string) error{
		"empty folder":     func(dir string) error { return os.Remove(filepath.Join(dir, "0000.json")) },
		"no folder":        os.RemoveAll,
		"recorder stopped": func(dir string) error { return os.WriteFile(filepath.Join(dir, record.IncompleteFile), nil, 0o644) },
		"cut off":          func(dir string) error { return os.Truncate(filepath.Join(dir, "0000.json"), 20) },
		"record missing": func(dir string) error {
			save(t, dir, "0001.json", &record.Record{Name: "two", Seq: 1})
			return os.Remove(filepath.Join(dir, "0000.json"))
		},
		"cannot be opened": func(dir string) error { return os.Symlink("nowhere", filepath.Join(dir, "0001.json")) },
		"unknown field": func(dir string) error {
			return os.WriteFile(filepath.Join(dir, "0001.json"), []byte(`{"Version":1,"New":true}`), 0o644)
		},
	} {
		good, dir := t.TempDir(), t.TempDir()
		save(t, good, "0000.json", &record.Record{Name: "one"})
		save(t, dir, "0000.json", &record.Record{Name: "one"})
		if err := breakIt(dir); err != nil {
			t.Fatal(err)
		}
		if recs, err := LoadRecords([]string{good, dir}); err == nil {
			t.Errorf("%s: no error, %d records", name, len(recs))
		}
	}
}
