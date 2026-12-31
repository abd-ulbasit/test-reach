package main

import (
	"maps"
	"slices"

	"testreach/internal/objects"
	"testreach/internal/record"
	"testreach/internal/snap"
)

// The recordings are of one version, and most commits are older. What a recording of the older
// version would say is not known, so every commit is asked three times:
//
//   - as it is: whatever was recorded counts, also functions that the older version does not have.
//     Those that only the older version has could not be watched, so they count as entered by every
//     test that used the program.
//   - fitted: the same without the functions that the older version does not have.
//   - at best: functions that only the older version has count as entered by nobody.
//
// None of them is a limit. A test may have entered a function in the older version that both
// versions have, because older code called it. No recording of another version shows that.

// unwatched counts the functions that only the older version has as entered by all.
func unwatched(recs []*record.Record, old, recorded *snap.Snapshot) []*record.Record {
	only := map[string][]string{}
	for main, p := range old.Programs {
		if now := recorded.Programs[main]; now != nil {
			only[main] = missing(p, now)
		}
	}
	out := make([]*record.Record, len(recs))
	for i, r := range recs {
		c := *r
		c.Programs = maps.Clone(r.Programs)
		for id, p := range c.Programs {
			p.NoTrap = slices.Concat(p.NoTrap, only[p.Main])
			c.Programs[id] = p
		}
		out[i] = &c
	}
	return out
}

// fit leaves out what the older version does not have: that was not entered then.
func fit(recs []*record.Record, old *snap.Snapshot) []*record.Record {
	out := make([]*record.Record, len(recs))
	for i, r := range recs {
		c := *r
		c.Programs = maps.Clone(r.Programs)
		for id, p := range c.Programs {
			p.NoTrap = having(p.NoTrap, old.Programs[p.Main])
			c.Programs[id] = p
		}
		c.Procs = append([]record.Proc{}, r.Procs...)
		for k := range c.Procs {
			q := &c.Procs[k]
			if q.Program == "" {
				continue
			}
			p := old.Programs[c.Programs[q.Program].Main]
			q.Hit, q.Live, q.Lines = having(q.Hit, p), having(q.Live, p), having(q.Lines, p)
		}
		out[i] = &c
	}
	return out
}

// missing lists the functions of p that other does not have.
func missing(p, other *objects.Program) []string {
	var out []string
	for _, l := range p.Symbols {
		if len(l) > 0 && l[0].Kind == objects.Func && !other.Has(l[0].Name) {
			out = append(out, l[0].Name)
		}
	}
	return out
}

func having(names []string, p *objects.Program) []string {
	if p == nil {
		return names // the rule then says that the program is unknown
	}
	out := make([]string, 0, len(names))
	for _, n := range names {
		if p.Has(n) {
			out = append(out, n)
		}
	}
	return out
}

// caches tells what keeping whole results would save. Go's own cache keeps the result of a test
// program as long as that program and the files it opened are the same. It does not see the
// servers, so for these tests its answer would be wrong whenever only a server changed. The
// second answer is a cache that looks at every program. Both are upper limits: files are left out.
func caches(old, now *snap.Snapshot, test string) (gos, whole bool) {
	same := func(main string) bool {
		a, b := old.Programs[main], now.Programs[main]
		return a != nil && b != nil && a.SHA256 != "" && a.SHA256 == b.SHA256
	}
	whole = len(old.Programs) == len(now.Programs)
	for main := range old.Programs {
		whole = whole && same(main)
	}
	return same(test), whole
}
