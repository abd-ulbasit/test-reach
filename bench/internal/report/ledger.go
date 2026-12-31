package report

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"sort"
	"strconv"
	"strings"

	"testreach/bench/internal/run"
	"testreach/bench/internal/stats"
)

// Key says which versions judged the random changes of which seed and project.
type Key struct {
	Seed, Tool, Bench, Project string
}

// Line is the ledger's memory of one Key. The ledger keeps every random change ever judged, by
// every version of the rule and also by runs that were stopped early, so that nobody can edit
// the rule until one seed comes out clean and show only that one. Changes are numbers, written
// as ranges, so that the file stays small.
type Line struct {
	Date string // when it was last added to
	Key
	Judged, Broke, Missed string
}

type sets struct {
	date                  string
	judged, broke, missed map[int]bool
}

// Add puts results into the ledger. Adding the same change again changes nothing, and a miss
// seen once stays. Traps and changes that did not compile are not random evidence.
func Add(path string, run_ Key, date string, results ...run.Result) error {
	all, err := load(path)
	if err != nil {
		return err
	}
	changed := false
	for _, r := range results {
		if r.Status != "ok" || r.Change.Trap {
			continue
		}
		n, err := number(r.Change.ID)
		if err != nil {
			return err
		}
		k := run_
		k.Project = r.Change.Project
		if all[k] == nil {
			all[k] = newSets()
		}
		s := all[k]
		s.date, s.judged[n], changed = date, true, true
		shared := r.Shared
		if shared == nil {
			shared = &run.Shared{}
		}
		if len(r.Failed) > 0 && r.NoAnswer == "" || len(shared.Failed) > 0 && shared.NoAnswer == "" {
			s.broke[n] = true
		}
		if len(r.Missed)+len(shared.Missed) > 0 {
			s.missed[n] = true
		}
	}
	if !changed {
		return nil
	}
	return save(path, all)
}

func newSets() *sets {
	return &sets{judged: map[int]bool{}, broke: map[int]bool{}, missed: map[int]bool{}}
}

// number is the running number at the end of a random change's id.
func number(id string) (int, error) {
	n, err := strconv.Atoi(id[strings.LastIndex(id, "-")+1:])
	if err != nil {
		return 0, fmt.Errorf("change id %q has no number: %w", id, err)
	}
	return n, nil
}

// load reads the ledger. A line that cannot be read is an error: it could hold a miss.
func load(path string) (map[Key]*sets, error) {
	all := map[Key]*sets{}
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return all, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	lines := bufio.NewScanner(f)
	lines.Buffer(nil, 1<<20)
	for n := 1; lines.Scan(); n++ {
		if strings.TrimSpace(lines.Text()) == "" {
			continue
		}
		var l Line
		err := json.Unmarshal(lines.Bytes(), &l)
		if err == nil {
			if all[l.Key] == nil {
				all[l.Key] = newSets()
			}
			s := all[l.Key]
			s.date = l.Date
			err = errors.Join(parse(l.Judged, s.judged), parse(l.Broke, s.broke), parse(l.Missed, s.missed))
		}
		if err != nil {
			return nil, fmt.Errorf("ledger %s line %d: %w", path, n, err)
		}
	}
	return all, lines.Err()
}

func save(path string, all map[Key]*sets) error {
	var lines []string
	for k, s := range all {
		data, err := json.Marshal(Line{Date: s.date, Key: k,
			Judged: ranges(s.judged), Broke: ranges(s.broke), Missed: ranges(s.missed)})
		if err != nil {
			return err
		}
		lines = append(lines, string(data))
	}
	sort.Strings(lines)
	if err := os.WriteFile(path+".tmp", []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}

// ranges writes a set of numbers as "0-3,7".
func ranges(set map[int]bool) string {
	var all []int
	for n := range set {
		all = append(all, n)
	}
	slices.Sort(all)
	var out []string
	for i := 0; i < len(all); {
		j := i
		for j+1 < len(all) && all[j+1] == all[j]+1 {
			j++
		}
		text := strconv.Itoa(all[i])
		if j > i {
			text += "-" + strconv.Itoa(all[j])
		}
		out, i = append(out, text), j+1
	}
	return strings.Join(out, ",")
}

func parse(text string, into map[int]bool) error {
	for part := range strings.SplitSeq(text, ",") {
		if part == "" {
			continue
		}
		from, to, ranged := strings.Cut(part, "-")
		if !ranged {
			to = from
		}
		a, errA := strconv.Atoi(from)
		b, errB := strconv.Atoi(to)
		if errA != nil || errB != nil || b < a {
			return fmt.Errorf("bad range %q", part)
		}
		for n := a; n <= b; n++ {
			into[n] = true
		}
	}
	return nil
}

// Sum is the whole ledger.
type Sum struct {
	Versions, Changes, Broke, Missed int
	Upper                            float64
}

// ReadLedger adds up the ledger.
func ReadLedger(path string) (Sum, error) {
	all, err := load(path)
	if err != nil {
		return Sum{}, err
	}
	var sum Sum
	versions := map[string]bool{}
	for k, s := range all {
		versions[k.Tool+" "+k.Bench] = true
		sum.Changes += len(s.judged)
		sum.Broke += len(s.broke)
		sum.Missed += len(s.missed)
	}
	sum.Versions = len(versions)
	sum.Upper = stats.Upper(sum.Missed, sum.Broke, 0.95)
	return sum, nil
}
