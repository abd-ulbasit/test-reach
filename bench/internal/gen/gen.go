// Package gen makes random changes to a project from a seed.
//
// It exists because hand-written traps only try what their author thought of. It never looks at
// what the tool would say. If it made changes that break nothing, or too few of a kind, a wrong
// rule would pass: so it aims at what recorded tests use, and it reports the share of each kind.
package gen

import (
	"fmt"
	"math/rand/v2"
	"sort"

	"testreach/bench/internal/change"
	"testreach/bench/internal/reach"
)

// Config says what to change.
type Config struct {
	Project string
	Tree    string // the pristine tree
	// Dir is the folder under Tree that "go list" runs in and that data files and links are
	// taken from, "" for Tree itself. With it, Tree can also hold an editable module cache,
	// whose libraries are then changed like any other.
	Dir string
	// TestPackages are the packages whose test files are compiled, nil for all of the module.
	TestPackages []string
	// OnlyUsed aims at nothing but what recorded tests entered or read, where it is known.
	OnlyUsed bool
	Patterns []string
	Usage    reach.Usage
	OtherEnv map[string]string // other values for stable variables
	TestEnv  []string
	LinkDirs []string
	Seed     int64
}

type kind struct {
	name   string
	weight int // percent of all changes, as long as every kind has something to change
	make   func(*source) *change.Change
}

// Groups that the weights must give at least 15 percent each.
var Groups = map[string][]string{
	"new files":      {"data file added", "embedded file added"},
	"links":          {"file behind a link", "link retargeted"},
	"swapped values": {"two variables swap values"},
	"start-up code":  {"new init()", "new start-up variable", "new test start-up", "start-up order"},
}

func kinds() []kind {
	return []kind{
		{"function body", 7, body}, {"comment line on top", 1, comment},
		{"new init()", 5, newInit}, {"new start-up variable", 5, newStartVar},
		{"new test start-up", 4, testStart}, {"start-up order", 4, startOrder},
		{"changed variable", 3, changedVar}, {"changed constant", 3, changedConst},
		{"two variables swap values", 17, swap}, {"struct tag", 3, structTag}, {"new method", 3, newMethod},
		{"data file changed", 3, dataChanged}, {"data file deleted", 2, dataDeleted},
		{"data file renamed", 2, dataRenamed}, {"data file added", 13, dataAdded},
		{"embedded file changed", 1, embedChanged}, {"embedded file added", 4, embedAdded},
		{"file behind a link", 12, behindLink}, {"link retargeted", 5, retarget},
		{"environment value", 2, envValue}, {"executable bit", 1, execBit},
	}
}

// attempts is how often one kind may fail to find something new before it counts as used up.
const attempts = 300

// Generate makes n changes. The same Config and n give the same changes, and a larger n only
// adds to the end, so a run can be extended.
func Generate(cfg Config, n int) (changes []change.Change, usedUp []string, err error) {
	s, err := load(cfg)
	if err != nil {
		return nil, nil, fmt.Errorf("read %s for changes: %w", cfg.Tree, err)
	}
	s.rng = rand.New(rand.NewPCG(uint64(cfg.Seed), 0x7265616368))
	list := kinds()
	made := make([]int, len(list))
	gone := make([]bool, len(list))
	seen := map[string]bool{}
	for len(changes) < n {
		k := next(list, made, gone)
		if k < 0 {
			break
		}
		c := s.try(list[k], seen)
		if c == nil {
			gone[k] = true
			usedUp = append(usedUp, list[k].name)
			continue
		}
		made[k]++
		c.ID = fmt.Sprintf("%s-%d-%04d", cfg.Project, cfg.Seed%1000000, len(changes))
		c.Project, c.Kind = cfg.Project, list[k].name
		changes = append(changes, *c)
	}
	sort.Strings(usedUp)
	return changes, usedUp, nil
}

// next is the kind that is furthest behind its share. Kinds are mixed all the way, so that
// stopping early keeps the mix.
func next(list []kind, made []int, gone []bool) int {
	best, bestAt := -1, 0.0
	for i, k := range list {
		at := (float64(made[i]) + 0.5) / float64(k.weight)
		if !gone[i] && (best < 0 || at < bestAt) {
			best, bestAt = i, at
		}
	}
	return best
}

func (s *source) try(k kind, seen map[string]bool) *change.Change {
	for range attempts {
		c := k.make(s)
		if c == nil {
			continue
		}
		key := k.name + "|" + c.Where + "|" + c.Desc
		if !seen[key] {
			seen[key] = true
			return c
		}
	}
	return nil
}
