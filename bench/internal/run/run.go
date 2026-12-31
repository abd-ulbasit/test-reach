// Package run plants each change, builds it, asks the tool for its plan, runs every test for
// real and writes down what happened.
//
// It is the judge. If it undid a change badly, ran fewer tests, or read a plan generously, it
// would report no wrong skips for a rule that skips wrongly.
package run

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"testreach/bench/internal/change"
	"testreach/bench/internal/project"
	"testreach/bench/internal/reach"
)

// Config is one benchmark run of one project.
type Config struct {
	Project *project.Project
	Tool    reach.Tool
	Self    string // this program, to start "drive" under the recorder
	Work    string // trees, programs and recordings
	Out     string // results
	Par     int    // changes at once
	Rows    []string
	Strict  string // settings for changes marked Strict, "" for none
	Fake    bool   // the tool is the fake: tell it the change, for its "truth" answers
	Seed    int64  // orders the second recording
	Part    int    // judge only the changes of this part, 1 to Parts
	Parts   int
	// ListOnly stops after the list of changes is written, for parts that are to share it.
	ListOnly bool
	GoEnv    map[string]string // where the go command is, for tests that build
	Judged   func(Result)      // called once for every judged change, before it is stored
	Log      func(format string, args ...any)
}

// Run judges every change that has no result yet. changes is called once, with what the
// recorded tests used, to get the changes.
func Run(cfg Config, changes func(tree string, usage reach.Usage) ([]change.Change, error)) error {
	if err := os.MkdirAll(filepath.Join(cfg.Out, "raw"), 0o755); err != nil {
		return err
	}
	results, err := openResults(filepath.Join(cfg.Out, cfg.Project.Name+".jsonl"))
	if err != nil {
		return err
	}
	defer results.close()
	if cfg.ListOnly {
		cfg.Par = 1
	}
	slots, err := bases(cfg)
	if err != nil {
		return err
	}
	list, err := stored(cfg, slots[0], changes)
	if err != nil {
		return err
	}
	if cfg.ListOnly {
		return nil
	}
	list = Share(list, cfg.Part, cfg.Parts)
	queue := make(chan change.Change)
	var wait sync.WaitGroup
	var mu sync.Mutex
	var failed error
	done := 0
	for _, s := range slots {
		wait.Add(1)
		go func() {
			defer wait.Done()
			for c := range queue {
				r := s.judge(c)
				mu.Lock()
				if cfg.Judged != nil {
					cfg.Judged(r)
				}
				done++
				cfg.Log("%s %d/%d %s: %s", cfg.Project.Name, done, len(list), c.ID, r.summary())
				if err := results.add(r); err != nil && failed == nil {
					failed = err
				}
				mu.Unlock()
			}
		}()
	}
	for _, c := range list {
		if !results.has(c.ID) {
			queue <- c
		} else {
			done++
		}
	}
	close(queue)
	wait.Wait()
	return failed
}

// Share is every Parts-th change, so that each part gets its share of every kind and trap.
func Share(list []change.Change, part, parts int) []change.Change {
	if parts < 2 {
		return list
	}
	var out []change.Change
	for i, c := range list {
		if i%parts == part-1 {
			out = append(out, c)
		}
	}
	return out
}

// stored keeps the list of changes beside the results, so that a resumed run judges the same
// changes even when a new recording would aim differently.
func stored(cfg Config, s *slot, make func(string, reach.Usage) ([]change.Change, error)) ([]change.Change, error) {
	path := filepath.Join(cfg.Out, cfg.Project.Name+"-changes.json")
	var list []change.Change
	data, err := os.ReadFile(path)
	if err == nil {
		return list, json.Unmarshal(data, &list)
	}
	usage, err := reach.ReadUsage(s.tree, s.recordings()...)
	if err != nil {
		return nil, fmt.Errorf("read what the recorded tests used: %w", err)
	}
	if list, err = make(s.tree, usage); err != nil {
		return nil, err
	}
	return list, writeJSON(path, list)
}

func writeJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", " ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(path+".tmp", data, 0o644); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}

// bases prepares one slot for each change judged at the same time.
func bases(cfg Config) ([]*slot, error) {
	var slots []*slot
	for i := range max(cfg.Par, 1) {
		s := newSlot(cfg, i)
		cfg.Log("%s: recording the base in slot %d", cfg.Project.Name, i)
		if err := s.base(); err != nil {
			return nil, fmt.Errorf("base of %s, slot %d: %w", cfg.Project.Name, i, err)
		}
		slots = append(slots, s)
	}
	return slots, nil
}
