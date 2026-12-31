// Package merge joins the results of the parts of one round.
//
// It exists because a round runs as several jobs. A part that is lost, stopped early or made
// from another list of changes must fail the merge: a smaller count with no misses would look
// like a clean round.
package merge

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"testreach/bench/internal/change"
	"testreach/bench/internal/run"
)

// Part is what one job left behind.
type Part struct {
	Dir     string
	Header  map[string]string
	Results map[string][]run.Result // by project
}

// Read loads the results folder of one part. Whatever can be read is returned even with an
// error elsewhere, because its misses still go into the ledger.
func Read(dir string) (Part, error) {
	p := Part{Dir: dir, Results: map[string][]run.Result{}}
	data, err := os.ReadFile(filepath.Join(dir, "header.json"))
	if err == nil {
		err = json.Unmarshal(data, &p.Header)
	}
	if err != nil {
		return p, fmt.Errorf("part %s has no readable header: %w", dir, err)
	}
	for _, project := range strings.Split(p.Header["projects"], ",") {
		p.Results[project], err = run.Read(filepath.Join(dir, project+".jsonl"))
		if err != nil {
			return p, err
		}
	}
	return p, nil
}

// same are the header entries that all parts of one round share.
var same = []string{"seed number", "tool", "benchmark", "mode", "arch", "projects", "only"}

// Check says whether the parts are one whole round. It returns the results of all of them.
func Check(parts []Part) (map[string][]run.Result, error) {
	if len(parts) == 0 {
		return nil, fmt.Errorf("no parts")
	}
	first := parts[0].Header
	if first["only"] != "" {
		return nil, fmt.Errorf("a run with -only %q is not a round", first["only"])
	}
	numbered := map[int]Part{}
	count := 0
	for _, p := range parts {
		for _, key := range same {
			if p.Header[key] != first[key] {
				return nil, fmt.Errorf("parts differ in %s: %q and %q", key, first[key], p.Header[key])
			}
		}
		var n, of int
		if _, err := fmt.Sscanf(p.Header["part"], "%d/%d", &n, &of); err != nil || n < 1 || n > of || count != 0 && of != count {
			return nil, fmt.Errorf("%s: bad part %q", p.Dir, p.Header["part"])
		}
		if _, twice := numbered[n]; twice {
			return nil, fmt.Errorf("part %d is given twice", n)
		}
		numbered[n], count = p, of
	}
	for n := 1; n <= count; n++ {
		if _, ok := numbered[n]; !ok {
			return nil, fmt.Errorf("part %d of %d is missing", n, count)
		}
	}
	return join(first["projects"], numbered, count)
}

// join checks, project by project, that every change of the list has a result from its part.
func join(projects string, parts map[int]Part, count int) (map[string][]run.Result, error) {
	out := map[string][]run.Result{}
	for _, project := range strings.Split(projects, ",") {
		var list []change.Change
		var bytesOfFirst []byte
		for n := 1; n <= count; n++ {
			data, err := os.ReadFile(filepath.Join(parts[n].Dir, project+"-changes.json"))
			if err != nil {
				return nil, fmt.Errorf("part %d did not get to %s: %w", n, project, err)
			}
			if n == 1 {
				bytesOfFirst = data
				if err := json.Unmarshal(data, &list); err != nil {
					return nil, err
				}
			} else if !bytes.Equal(data, bytesOfFirst) {
				return nil, fmt.Errorf("part %d judged another list of %s changes than part 1; "+
					"make one list with -list-only and give it to every part with -changes", n, project)
			}
		}
		for n := 1; n <= count; n++ {
			results, err := judged(parts[n], project, run.Share(list, n, count))
			if err != nil {
				return nil, fmt.Errorf("part %d: %w", n, err)
			}
			out[project] = append(out[project], results...)
		}
	}
	return out, nil
}

func judged(p Part, project string, want []change.Change) ([]run.Result, error) {
	have := map[string]run.Result{}
	for _, r := range p.Results[project] {
		if r.Status != "error" {
			have[r.Change.ID] = r
		}
	}
	var out []run.Result
	for _, c := range want {
		r, ok := have[c.ID]
		if !ok {
			return nil, fmt.Errorf("%d of %d %s changes have a result; %s has none", len(have), len(want), project, c.ID)
		}
		out = append(out, r)
	}
	return out, nil
}
