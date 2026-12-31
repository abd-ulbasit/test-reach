package main

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"testreach/internal/record"
	"testreach/internal/rule"
	"testreach/internal/snap"
)

// TestAPartOfTheTestsGetsTheSameAnswers asks about each test in a part of its own, and holds the
// answer against the one for all tests together. The first test reads a file that changed, the
// second reads the program that the third one starts, and the program changed too.
func TestAPartOfTheTestsGetsTheSameAnswers(t *testing.T) {
	folder := t.TempDir()
	file := func(path string) record.File { return record.File{Op: record.Open, Path: path, Real: path} }
	link := record.File{Op: record.Open, Path: "/src/link/x", Real: "/src/same", Links: []record.Link{{Path: "/src/link", Target: "."}}}
	server := record.Program{Path: "/src/dist/server", Main: "m/server", SHA256: "1"}
	save(t, folder, "T1", record.Program{}, file("/src/notes"), link)
	save(t, folder, "T2", record.Program{}, file("/src/same"), file("/src/dist/server"))
	save(t, folder, "T3", server, file("/src/same"))
	old := tree("a", "one", snap.Entry{Type: "link", Target: "."})
	now := tree("b", "two", snap.Entry{Type: "link", Target: "elsewhere"})

	all := answersFor(t, folder, old, now, "T1", "T2", "T3")
	if all["T3"].Run || !all["T1"].Run || !all["T2"].Run {
		t.Fatalf("this case shows nothing: %+v", all)
	}
	for _, name := range []string{"T1", "T2", "T3"} {
		if got := answersFor(t, folder, old, now, name)[name]; !reflect.DeepEqual(got, all[name]) {
			t.Errorf("%s alone: %+v\nwith all tests: %+v", name, got, all[name])
		}
	}
}

// TestWhichRecordingsBelongToThisPart covers the names of folders. A recording that ends up on the
// wrong side would make its test run in every answer, or bend the answers for others.
func TestWhichRecordingsBelongToThisPart(t *testing.T) {
	for _, c := range []struct {
		folder, test string
		own, others  int
		refused      bool
	}{
		{folder: "T1", test: "T1", own: 1},
		{folder: "e2e.T1", test: "e2e/T1", own: 1},
		{folder: "T2", test: "T2", others: 1},
		{folder: "T2", test: "T1", refused: true},
		{folder: "T1", test: "T2", refused: true},
	} {
		folder := t.TempDir()
		saveAs(t, folder, c.folder, c.test, record.Program{}, record.File{Op: record.Open, Path: "/x", Real: "/x"})
		s := &study{seconds: map[string]float64{"T1": 1, "e2e/T1": 1}}
		own, others, err := s.recordings(folder)
		if len(own) != c.own || len(others) != c.others || (err != nil) != c.refused {
			t.Errorf("folder %s with %s: %d of this part, %d others, error %v; want %+v", c.folder, c.test, len(own), len(others), err, c)
		}
	}
}

func answersFor(t *testing.T, folder string, old, now *snap.Snapshot, tests ...string) map[string]rule.Decision {
	t.Helper()
	s := &study{seconds: map[string]float64{}, tests: tests, config: &rule.Config{BuildInputs: []string{}, Isolated: "yes", Outside: "nothing outside counts",
		Ignore: []rule.Exception{{Row: rule.RowEnv, What: "*", Why: "the tests here have no environment"}}}}
	for _, name := range tests {
		s.seconds[name] = 1
	}
	own, others, err := s.recordings(folder)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := s.decide(old, now, 1, append(own, others...))
	if err != nil {
		t.Fatal(err)
	}
	return index(plan)
}

func tree(commit, notes string, link snap.Entry) *snap.Snapshot {
	return &snap.Snapshot{Commit: commit, Root: "/src", Tree: map[string]snap.Entry{
		".":     {Type: "dir", Names: []string{"dist", "link", "notes", "same"}},
		"notes": {Type: "file", Hash: notes},
		"same":  {Type: "file", Hash: "same"},
		"link":  link,
	}}
}

func save(t *testing.T, folder, name string, program record.Program, files ...record.File) {
	t.Helper()
	saveAs(t, folder, name, name, program, files...)
}

func saveAs(t *testing.T, folder, inside, name string, program record.Program, files ...record.File) {
	t.Helper()
	rec := &record.Record{Version: record.Version, Name: name, Run: "run of " + name, Status: record.Pass, Root: "/src", Commit: "a"}
	proc := record.Proc{ID: 1, Files: files}
	if program.Main != "" {
		rec.Programs = map[string]record.Program{"p": program}
	}
	rec.Procs = []record.Proc{proc}
	dir := filepath.Join(folder, inside)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(filepath.Join(dir, fmt.Sprintf("%04d.json", rec.Seq)))
	if err != nil {
		t.Fatal(err)
	}
	if err := rec.Write(f); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}
