package record

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
)

// IncompleteFile is in a recording folder while the recorder runs, and stays if it did not
// finish. Records next to it can not be trusted to be all there is.
const IncompleteFile = "INCOMPLETE"

// ReadDir reads every record of one recording, in order. It refuses an unfinished one.
func ReadDir(dir string) ([]*Record, error) {
	if why, err := os.ReadFile(filepath.Join(dir, IncompleteFile)); err == nil {
		return nil, fmt.Errorf("read recording %s: incomplete: %s", dir, why)
	} else if !os.IsNotExist(err) {
		return nil, fmt.Errorf("read recording %s: %w", dir, err)
	}
	names, err := filepath.Glob(filepath.Join(dir, "[0-9]*.json"))
	if err != nil {
		return nil, fmt.Errorf("read recording %s: %w", dir, err)
	}
	if len(names) == 0 {
		return nil, fmt.Errorf("read recording %s: no records", dir)
	}
	sort.Strings(names)
	var out []*Record
	for i, name := range names {
		f, err := os.Open(name)
		if err != nil {
			return nil, fmt.Errorf("read recording %s: %w", dir, err)
		}
		rec, err := Read(f)
		f.Close()
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		if rec.Seq != i {
			return nil, fmt.Errorf("read recording %s: record %d is missing", dir, i)
		}
		out = append(out, rec)
	}
	return out, nil
}
