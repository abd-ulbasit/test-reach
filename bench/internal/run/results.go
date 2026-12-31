package run

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"

	"testreach/bench/internal/change"
)

// Result is one line of the results file. Every number of the report comes from these.
type Result struct {
	Change change.Change
	Status string // "ok", "nocompile" or "error"
	Error  string `json:",omitempty"`

	Tests             int                 `json:",omitempty"` // tests of the new version, all of them run
	Failed            []string            `json:",omitempty"` // failed both times
	Unconfirmed       []string            `json:",omitempty"` // failed once
	Selected          []string            `json:",omitempty"`
	Missed            []string            `json:",omitempty"` // failed and not selected: wrong skips
	MissedUnconfirmed []string            `json:",omitempty"`
	NoList            string              `json:",omitempty"` // why the new test program could not list its tests; those of the base were run
	NoAnswer          string              `json:",omitempty"` // "reach plan" gave an error, so all tests are selected
	Shared            *Shared             `json:",omitempty"` // the same with servers that all tests share
	Hidden            []string            `json:",omitempty"` // selected, fail in the full run, pass in the reduced one
	Reduced           bool                `json:",omitempty"` // the reduced run was made
	Everything        []string            `json:",omitempty"`
	Without           map[string][]string `json:",omitempty"` // row switched off: what is then missed
	Outputs           map[string]string   `json:",omitempty"`
	Repaired          []string            `json:",omitempty"` // left behind by build or tests
	Millis            int64
}

func (r Result) summary() string {
	if r.Status != "ok" {
		return r.Status + " " + r.Change.Kind
	}
	return fmt.Sprintf("%s: %d failed, %d of %d selected, %d missed (%d ms)",
		r.Change.Kind, len(r.Failed), len(r.Selected), r.Tests, len(r.Missed), r.Millis)
}

// Read loads a results file. A line cut off by a stop is dropped; a later line for the same
// change replaces an earlier one.
func Read(path string) ([]Result, error) {
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []Result
	at := map[string]int{}
	lines := bufio.NewScanner(f)
	lines.Buffer(nil, 64<<20)
	for lines.Scan() {
		var r Result
		if json.Unmarshal(lines.Bytes(), &r) != nil {
			continue
		}
		if i, ok := at[r.Change.ID]; ok {
			out[i] = r
			continue
		}
		at[r.Change.ID] = len(out)
		out = append(out, r)
	}
	return out, lines.Err()
}

type resultFile struct {
	f    *os.File
	done map[string]bool
}

// openResults reopens a results file for resuming. Changes that ended in an error run again.
func openResults(path string) (*resultFile, error) {
	old, err := Read(path)
	if err != nil {
		return nil, fmt.Errorf("read earlier results: %w", err)
	}
	done := map[string]bool{}
	for _, r := range old {
		done[r.Change.ID] = r.Status != "error"
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_RDWR, 0o644)
	if err != nil {
		return nil, err
	}
	// End a line that a stop cut off, so that the next one stands alone.
	if info, err := f.Stat(); err == nil && info.Size() > 0 {
		last := make([]byte, 1)
		if _, err := f.ReadAt(last, info.Size()-1); err == nil && last[0] != '\n' {
			if _, err := f.WriteString("\n"); err != nil {
				return nil, err
			}
		}
	}
	return &resultFile{f: f, done: done}, nil
}

func (r *resultFile) has(id string) bool { return r.done[id] }

func (r *resultFile) add(res Result) error {
	data, err := json.Marshal(res)
	if err != nil {
		return err
	}
	_, err = r.f.Write(append(scrub(data), '\n'))
	return err
}

// scrub takes the home folder out of texts that are kept: no result file names a user.
func scrub(data []byte) []byte {
	home, err := os.UserHomeDir()
	if err != nil || len(home) < 2 {
		return data
	}
	return bytes.ReplaceAll(data, []byte(home), []byte("~"))
}

func (r *resultFile) close() { r.f.Close() }
