package rule

import "testreach/internal/record"

// LoadRecords reads every record of the given recordings.
func LoadRecords(dirs []string) ([]*record.Record, error) {
	var out []*record.Record
	for _, dir := range dirs {
		recs, err := record.ReadDir(dir)
		if err != nil {
			return nil, err
		}
		out = append(out, recs...)
	}
	return out, nil
}
