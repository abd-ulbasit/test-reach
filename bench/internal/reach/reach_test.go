package reach

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// For: a skipped test taken as selected.
func TestSelectedIsWhatRuns(t *testing.T) {
	p := Plan{Tests: []Decision{{Test: "a", Run: true}, {Test: "b"}, {Test: "c", Run: true}}}
	if got := p.Selected(); len(got) != 2 || !got["a"] || !got["c"] {
		t.Fatal(got)
	}
}

// For: a plan that cannot be read treated as "no answer", which the judge counts as all
// selected, and a tool that fails not treated as "no answer".
func TestPlanThatFailsAndPlanThatCannotBeRead(t *testing.T) {
	path := filepath.Join(t.TempDir(), "reach")
	for _, c := range []struct {
		script   string
		noAnswer bool
	}{
		{"exit 1", true},
		{`echo '{"Tests":[],"New field":1}'`, false},
		{`echo 'not json'`, false},
	} {
		if err := os.WriteFile(path, []byte("#!/bin/sh\n"+c.script+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		_, _, err := Tool{Path: path}.Plan("old", "new", "tests", nil, "")
		if err == nil || errors.As(err, &NoAnswer{}) != c.noAnswer {
			t.Errorf("%s: %v, want no answer %v", c.script, err, c.noAnswer)
		}
	}
}
