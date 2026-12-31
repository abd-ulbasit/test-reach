package main

import (
	"fmt"
	"maps"
	"slices"

	"testreach/internal/record"
	"testreach/internal/snap"
)

// otherBuilds lists the recorded programs that are not the ones the snapshot of the recorded
// version describes. The replay allows that, as a study of many commits must, so it has to be
// said: a snapshot made with other flags than the recording would speak about other programs.
func otherBuilds(recorded *snap.Snapshot, recs []*record.Record) []string {
	out := map[string]bool{}
	for _, r := range recs {
		for _, p := range r.Programs {
			switch s := recorded.Programs[p.Main]; {
			case s == nil:
				out[fmt.Sprintf("%s: recorded, and not in the snapshot", p.Main)] = true
			case s.SHA256 != p.SHA256:
				out[fmt.Sprintf("%s: recorded %s, snapshot %s", p.Main, p.SHA256, s.SHA256)] = true
			}
		}
	}
	return slices.Sorted(maps.Keys(out))
}
