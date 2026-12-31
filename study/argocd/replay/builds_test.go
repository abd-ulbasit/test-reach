package main

import (
	"slices"
	"testing"

	"testreach/internal/objects"
	"testreach/internal/record"
	"testreach/internal/snap"
)

func TestOtherBuilds(t *testing.T) {
	s := &snap.Snapshot{Programs: map[string]*objects.Program{"server": {SHA256: "1"}, "ctl": {SHA256: "2"}}}
	ran := func(main, sha string) *record.Record {
		return &record.Record{Programs: map[string]record.Program{"p": {Main: main, SHA256: sha}}}
	}
	if got := otherBuilds(s, []*record.Record{ran("server", "1"), ran("ctl", "2")}); len(got) != 0 {
		t.Errorf("the same builds: %v", got)
	}
	got := otherBuilds(s, []*record.Record{ran("server", "9"), ran("server", "9"), ran("new", "3")})
	want := []string{"new: recorded, and not in the snapshot", "server: recorded 9, snapshot 1"}
	if !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}
