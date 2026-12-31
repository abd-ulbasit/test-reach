package report

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"

	"testreach/bench/internal/run"
	"testreach/bench/internal/stats"
)

// Entry is one random change judged once. The ledger keeps every one of them, from every
// version of the rule and also from runs that were stopped early, so that nobody can edit the
// rule until one seed comes out clean and show only that one.
type Entry struct {
	Date          string
	Seed          string
	Tool, Bench   string
	Project       string
	Change, Kind  string
	Broke, Missed bool
}

// Append adds the outcome of one change to the ledger. Traps and changes that did not compile
// are not random evidence and are left out.
func Append(path string, e Entry, r run.Result) error {
	if r.Status != "ok" || r.Change.Trap {
		return nil
	}
	e.Project, e.Change, e.Kind = r.Change.Project, r.Change.ID, r.Change.Kind
	e.Broke, e.Missed = len(r.Failed) > 0, len(r.Missed) > 0
	data, err := json.Marshal(e)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_, err = f.Write(append(data, '\n'))
	return errors.Join(err, f.Close())
}

// Sum is the whole ledger. A change that was judged twice by the same versions counts once, so
// that running a seed again cannot make the limit look better; a miss in any of them counts.
type Sum struct {
	Versions, Changes, Broke, Missed int
	Upper                            float64
}

// ReadLedger adds up the ledger. A line that cannot be read is an error: it could hold a miss.
func ReadLedger(path string) (Sum, error) {
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Sum{Upper: 1}, nil
	}
	if err != nil {
		return Sum{}, err
	}
	defer f.Close()
	changes := map[string]Entry{}
	versions := map[string]bool{}
	lines := bufio.NewScanner(f)
	for n := 1; lines.Scan(); n++ {
		if strings.TrimSpace(lines.Text()) == "" {
			continue
		}
		var e Entry
		if err := json.Unmarshal(lines.Bytes(), &e); err != nil {
			return Sum{}, fmt.Errorf("ledger %s line %d: %w", path, n, err)
		}
		versions[e.Tool+" "+e.Bench] = true
		key := strings.Join([]string{e.Seed, e.Tool, e.Bench, e.Project, e.Change}, " ")
		old := changes[key]
		e.Broke, e.Missed = e.Broke || old.Broke, e.Missed || old.Missed
		changes[key] = e
	}
	sum := Sum{Versions: len(versions), Changes: len(changes)}
	for _, e := range changes {
		if e.Broke {
			sum.Broke++
		}
		if e.Missed {
			sum.Missed++
		}
	}
	sum.Upper = stats.Upper(sum.Missed, sum.Broke, 0.95)
	return sum, lines.Err()
}
