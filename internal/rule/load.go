package rule

import "testreach/internal/record"

// LoadRecords reads every record of the given recordings.
func LoadRecords(dirs []string) ([]*record.Record, error) {
	var out []*record.Record
	names := pool{}
	for _, dir := range dirs {
		recs, err := record.ReadDir(dir)
		if err != nil {
			return nil, err
		}
		for _, r := range recs {
			names.share(r)
		}
		out = append(out, recs...)
	}
	return out, nil
}

// pool keeps one copy of every name. The same ten thousands of function names stand in the
// record of every test, and a thousand recordings would not fit into memory otherwise.
type pool map[string]string

func (p pool) one(s string) string {
	if have, ok := p[s]; ok {
		return have
	}
	p[s] = s
	return s
}

func (p pool) share(r *record.Record) {
	for i := range r.Procs {
		q := &r.Procs[i]
		for _, list := range [][]string{q.Hit, q.Live, q.Lines, q.Types} {
			for k := range list {
				list[k] = p.one(list[k])
			}
		}
		for k := range q.Files {
			f := &q.Files[k]
			f.Path, f.Real, f.SHA256 = p.one(f.Path), p.one(f.Real), p.one(f.SHA256)
		}
	}
}
