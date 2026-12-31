package main

import (
	"path/filepath"
	"strings"
	"testing"

	"testreach/internal/objects"
	"testreach/internal/snap"
)

// one is a snapshot of one version with one program.
func one(tags, main string) *snap.Snapshot {
	return &snap.Snapshot{
		Version: 1, Commit: "c", Root: "/src", Tool: "t", EnvWhole: true,
		Programs: map[string]*objects.Program{main: {SHA256: main}},
		Compiled: map[string][]string{main: {main + ".go"}},
		Tree:     map[string]snap.Entry{"a": {Type: "file", Hash: "1"}},
		Build:    map[string]string{"GOVERSION": "go1", "tags": tags},
		Env:      map[string]string{"HOME": "h"},
	}
}

func TestMergeKeepsAllPrograms(t *testing.T) {
	dir := t.TempDir()
	plain, tagged, out := filepath.Join(dir, "p"), filepath.Join(dir, "t"), filepath.Join(dir, "o")
	if err := one("", "server").Save(plain); err != nil {
		t.Fatal(err)
	}
	if err := one("e2e", "e2e.test").Save(tagged); err != nil {
		t.Fatal(err)
	}
	if err := run(out, []string{plain, tagged}); err != nil {
		t.Fatal(err)
	}
	s, err := snap.Load(out)
	if err != nil {
		t.Fatal(err)
	}
	for _, main := range []string{"server", "e2e.test"} {
		if s.Programs[main] == nil || s.Programs[main].SHA256 != main || len(s.Compiled[main]) != 1 {
			t.Errorf("%s: %+v", main, s)
		}
	}
	if got, want := s.Build["tags"], `"" for [server], "e2e" for [e2e.test]`; got != want || s.Build["GOVERSION"] != "go1" {
		t.Errorf("build %v, want tags %s", s.Build, want)
	}
}

func TestMergeRefusesWhatDiffers(t *testing.T) {
	for field, change := range map[string]func(*snap.Snapshot){
		"Commit":   func(s *snap.Snapshot) { s.Commit = "d" },
		"Root":     func(s *snap.Snapshot) { s.Root = "/other" },
		"Tree":     func(s *snap.Snapshot) { s.Tree["a"] = snap.Entry{Type: "file", Hash: "2"} },
		"Build":    func(s *snap.Snapshot) { s.Build["GOVERSION"] = "go2" },
		"Env":      func(s *snap.Snapshot) { s.Env["HOME"] = "other" },
		"EnvWhole": func(s *snap.Snapshot) { s.EnvWhole = false },
		"Tool":     func(s *snap.Snapshot) { s.Tool = "u" },
	} {
		other := one("e2e", "e2e.test")
		change(other)
		if _, err := merge(one("", "server"), other); err == nil || !strings.Contains(err.Error(), field) {
			t.Errorf("another %s: %v", field, err)
		}
	}
	if _, err := merge(one("", "server"), one("e2e", "server")); err == nil {
		t.Error("the same program twice was accepted")
	}
}
