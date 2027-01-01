package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A share that is started again must not touch a change of another share.
func TestShareStaysTheSameWithEarlierResults(t *testing.T) {
	list, earlier := t.TempDir(), t.TempDir()
	write := func(path, text string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(list, "changes.json"), `[{"ID":"a"},{"ID":"b"},{"ID":"c"},{"ID":"d"},{"ID":"e"},{"ID":"f"}]`)
	write(filepath.Join(earlier, "results.jsonl"), `{"Change":{"ID":"a"},"Status":"all"}
{"Change":{"ID":"c"},"Status":"error"}
{"Change":{"ID":"d"},"Status":"judged"}
`)
	ids := func(part, earlier string) string {
		t.Helper()
		changes, err := share(list, part, earlier)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, c := range changes {
			out = append(out, c.ID)
		}
		return strings.Join(out, " ")
	}
	for _, c := range []struct{ part, earlier, want string }{
		{"1/2", "", "a c e"}, {"2/2", "", "b d f"}, {"1/2", earlier, "c e"}, {"2/2", earlier, "b f"},
	} {
		if got := ids(c.part, c.earlier); got != c.want {
			t.Errorf("share %s with earlier results %q: %s, want %s", c.part, c.earlier, got, c.want)
		}
	}
}
