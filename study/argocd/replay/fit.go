package main

import (
	"maps"

	"testreach/internal/objects"
	"testreach/internal/record"
	"testreach/internal/snap"
)

// The recordings are of one version, and most commits are older. Taken as they are, a test runs
// whenever it entered a function that the older version does not have yet. That is safe, and it
// makes the older commits look worse than they would with a recording of their own. So every
// commit is asked twice: with the recordings as they are, and with recordings fitted to it.
// Neither is what a recording of that very version would say; the report must give both.

// fit makes the recordings speak about an older version. A function that it does not have was not
// entered then. A function that it has and the recorded version has not counts as entered by every
// test that used the program, because nobody could watch it.
func fit(recs []*record.Record, old, recorded *snap.Snapshot) []*record.Record {
	unwatched := map[string][]string{}
	for main, p := range old.Programs {
		if now := recorded.Programs[main]; now != nil {
			unwatched[main] = missing(p, now)
		}
	}
	out := make([]*record.Record, len(recs))
	for i, r := range recs {
		c := *r
		c.Programs = maps.Clone(r.Programs)
		for id, p := range c.Programs {
			p.NoTrap = append(having(p.NoTrap, old.Programs[p.Main]), unwatched[p.Main]...)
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
