package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"testreach/internal/record"
	"testreach/internal/rule"
)

// All tests of Argo CD, recorded twice, do not fit into the memory of one machine, so each machine
// takes some of them. But the rule can not look at some tests alone: it asks whether anybody at all
// read a changed file, and which files are programs that some test starts. So the recordings of the
// other tests come along as one made-up test that holds only their files and programs. Without it
// a changed file that only another test reads would look like one that nobody knows, and too many
// tests would run.

// recordings reads the recordings under a folder: those of the tests of this part, and a digest of
// all others. A test without a finished recording is simply not there, and the rule then runs it.
func (s *study) recordings(dir string) (own, others []*record.Record, err error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, nil, err
	}
	var dirs []string
	rest := newDigest("the tests of other parts in " + filepath.Base(dir))
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		path := filepath.Join(dir, e.Name())
		if _, err := os.Stat(filepath.Join(path, record.IncompleteFile)); err == nil {
			fmt.Printf("%s: the recording is not complete, the test runs\n", e.Name())
			continue
		}
		if s.mine(testOf(e.Name())) {
			dirs = append(dirs, path)
			continue
		}
		recs, err := record.ReadDir(path)
		if err != nil {
			return nil, nil, err
		}
		for _, r := range recs {
			if s.mine(r.Name) {
				return nil, nil, fmt.Errorf("%s holds a recording of %s, which is a test of this part", path, r.Name)
			}
			rest.add(r)
		}
	}
	if own, err = rule.LoadRecords(dirs); err != nil {
		return nil, nil, err
	}
	for _, r := range own {
		if !r.Setup && !s.mine(r.Name) {
			return nil, nil, fmt.Errorf("a folder of this part holds a recording of %q, which is not a test of it", r.Name)
		}
	}
	return own, rest.records(), nil
}

// mine tells whether a test belongs to this part. The list of times says so.
func (s *study) mine(test string) bool {
	_, ok := s.seconds[test]
	return ok
}

// testOf gives the test that a folder of recordings is named after. The etcd study writes
// "e2e.TestX" for "e2e/TestX", because a folder name can not hold a slash.
func testOf(folder string) string { return strings.Replace(folder, ".", "/", 1) }

// digest gathers the files and programs of many records, each one once.
type digest struct {
	rec      record.Record
	files    map[fileKey]bool
	programs map[programKey]bool
}

// fileKey is a record.File in a form that can be compared.
type fileKey struct {
	op                     record.Op
	path, real, links, sha string
	missing, made          bool
}

type programKey struct{ path, main, sha string }

func newDigest(name string) *digest {
	return &digest{
		rec:   record.Record{Version: record.Version, Name: name, Run: name, Status: record.Pass, Programs: map[string]record.Program{}, Procs: []record.Proc{{ID: 1}}},
		files: map[fileKey]bool{}, programs: map[programKey]bool{},
	}
}

func (d *digest) add(r *record.Record) {
	for _, p := range r.Programs {
		k := programKey{p.Path, p.Main, p.SHA256}
		if !d.programs[k] {
			d.programs[k] = true
			d.rec.Programs[fmt.Sprintf("%d", len(d.programs))] = record.Program{Path: p.Path, Main: p.Main, SHA256: p.SHA256}
		}
	}
	all := &d.rec.Procs[0]
	for i := range r.Procs {
		for _, f := range r.Procs[i].Files {
			k := fileKey{op: f.Op, path: f.Path, real: f.Real, sha: f.SHA256, missing: f.Missing, made: f.Made}
			if len(f.Links) > 0 {
				k.links = fmt.Sprintf("%+v", f.Links)
			}
			if !d.files[k] {
				d.files[k] = true
				all.Files = append(all.Files, f)
			}
		}
	}
}

// records is empty if there was nothing to add.
func (d *digest) records() []*record.Record {
	if len(d.programs)+len(d.files) == 0 {
		return nil
	}
	return []*record.Record{&d.rec}
}
