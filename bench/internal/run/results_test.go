package run

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"testreach/bench/internal/change"
)

func TestResumeAfterAStop(t *testing.T) {
	path := filepath.Join(t.TempDir(), "r.jsonl")
	// A finished change, a failed one, and a line that a stop cut off.
	os.WriteFile(path, []byte(`{"Change":{"ID":"a"},"Status":"ok"}`+"\n"+
		`{"Change":{"ID":"b"},"Status":"error"}`+"\n"+`{"Change":{"ID":"c"},"Sta`), 0o644)
	f, err := openResults(path)
	if err != nil {
		t.Fatal(err)
	}
	if !f.has("a") || f.has("b") || f.has("c") {
		t.Fatal(f.done)
	}
	if err := f.add(Result{Change: change.Change{ID: "b"}, Status: "ok"}); err != nil {
		t.Fatal(err)
	}
	f.close()
	all, err := Read(path)
	if err != nil || len(all) != 2 || all[1].Change.ID != "b" || all[1].Status != "ok" {
		t.Fatal(all, err)
	}
}

func TestMissingAndConfirmed(t *testing.T) {
	confirmed, once := both([]string{"a", "b"}, []string{"b", "c"})
	if !slices.Equal(confirmed, []string{"b"}) || !slices.Equal(once, []string{"a", "c"}) {
		t.Fatal(confirmed, once)
	}
	if got := missing([]string{"a", "b"}, map[string]bool{"a": true}); !slices.Equal(got, []string{"b"}) {
		t.Fatal(got)
	}
}
