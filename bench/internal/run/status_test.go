package run

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"testreach/bench/internal/change"
	"testreach/bench/internal/project"
	"testreach/bench/internal/reach"
)

// For: the settings keeping "Isolated", losing something else, or being changed in place.
func TestNotIsolatedDropsOnlyThatWord(t *testing.T) {
	g := newRig(t, "TestA", passes)
	tool, err := g.notIsolated(g.cfg.Tool)
	if err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]string{
		tool.Config:       "{\n \"Keep\": 1\n}",
		g.cfg.Tool.Config: `{"Isolated":true,"Keep":1}`,
	} {
		if got, err := os.ReadFile(path); err != nil || string(got) != want {
			t.Errorf("%s holds %q, want %q: %v", filepath.Base(path), got, want, err)
		}
	}
	if none, err := g.notIsolated(reach.Tool{}); err != nil || none.Config != "" {
		t.Errorf("without settings: %q %v", none.Config, err)
	}
}

// For: a change that does not apply, does not compile or is not undone counted as judged.
func TestWhatWentWrongIsTheStatus(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "source")
	write(t, filepath.Join(source, "a.txt"), "a\n")
	cfg := Config{Project: project.Shop(source), Work: filepath.Join(root, "work"), Out: filepath.Join(root, "out")}
	s := newSlot(cfg, 0)
	write(t, filepath.Join(s.tree, "a.txt"), "a\n")
	if err := newRepository(s.tree); err != nil {
		t.Fatal(err)
	}
	// The tree has no programs, so no version of it compiles.
	edit := change.Edit{Op: change.Write, Path: "new.txt", New: "x"}
	if r := s.judge(change.Change{ID: "nocompile", Edits: []change.Edit{edit}}); r.Status != "nocompile" || r.Error == "" {
		t.Errorf("does not compile: %q %q", r.Status, r.Error)
	}
	if _, err := os.Stat(filepath.Join(s.tree, "new.txt")); err == nil {
		t.Error("the change was not undone")
	}
	bad := change.Edit{Op: change.Delete, Path: "not-there"}
	if r := s.judge(change.Change{ID: "noapply", Edits: []change.Edit{bad}}); r.Status != "error" || r.Error == "" {
		t.Errorf("does not apply: %q %q", r.Status, r.Error)
	}
	cfg.Project.Source = filepath.Join(root, "gone") // now the tree cannot be put back as it was
	if r := s.judge(change.Change{ID: "noundo", Edits: []change.Edit{edit}}); r.Status != "error" {
		t.Errorf("cannot undo: %q %q", r.Status, r.Error)
	}
}

// For: a part of a shared benchmark leaving changes out or judging them twice.
func TestPartsShareEveryChangeOnce(t *testing.T) {
	var list []change.Change
	for _, id := range []string{"a", "b", "c", "d", "e"} {
		list = append(list, change.Change{ID: id})
	}
	var got []string
	for part := 1; part <= 3; part++ {
		for _, c := range Share(list, part, 3) {
			got = append(got, c.ID)
		}
	}
	slices.Sort(got)
	same(t, "all parts", got, "a", "b", "c", "d", "e")
	if len(Share(list, 0, 1)) != 5 {
		t.Error("one part is not the whole list")
	}
}

// For: strict settings that speak about another folder than the one of this slot, or a slot that
// changes the settings of the others.
func TestStrictSettingsNameTheSlot(t *testing.T) {
	g := newRig(t, "TestA", passes)
	shared := filepath.Join(t.TempDir(), "strict.json")
	write(t, shared, `{"What": "SLOT/env and SLOT"}`)
	g.cfg.Strict = shared
	if err := g.strictHere(); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]string{
		g.cfg.toolFor(change.Change{Strict: true}).Config: `{"What": "` + g.dir + `/env and ` + g.dir + `"}`,
		shared: `{"What": "SLOT/env and SLOT"}`,
	} {
		if got, err := os.ReadFile(path); err != nil || string(got) != want {
			t.Errorf("%s holds %q, want %q: %v", filepath.Base(path), got, want, err)
		}
	}
	g.cfg.Strict = ""
	if err := g.strictHere(); err != nil || g.cfg.Strict != "" {
		t.Errorf("a project without strict settings: %q, %v", g.cfg.Strict, err)
	}
}
