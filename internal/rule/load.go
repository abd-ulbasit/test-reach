package rule

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"testreach/internal/record"
)

// LoadRecords reads every record below the given folders. One that cannot be read, or a run that
// did not end properly, is an error: a missing record could hide that a server was running.
func LoadRecords(dirs []string) ([]*record.Record, error) {
	var out []*record.Record
	for _, dir := range dirs {
		files, err := filepath.Glob(filepath.Join(dir, "*"))
		if err != nil {
			return nil, fmt.Errorf("list recordings in %s: %w", dir, err)
		}
		sort.Strings(files)
		n := len(out)
		for _, f := range files {
			if strings.HasPrefix(filepath.Base(f), "incomplete") {
				return nil, fmt.Errorf("recording %s did not end properly", dir)
			}
			if filepath.Ext(f) != ".json" {
				continue
			}
			r, err := loadRecord(f)
			if err != nil {
				return nil, err
			}
			out = append(out, r)
		}
		if len(out) == n {
			return nil, fmt.Errorf("no recordings in %s", dir)
		}
	}
	return out, nil
}

func loadRecord(path string) (*record.Record, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open recording: %w", err)
	}
	defer f.Close()
	r, err := record.Read(f)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return r, nil
}
