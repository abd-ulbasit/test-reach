package fake

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"testreach/bench/internal/change"
)

func TestTruthAnswers(t *testing.T) {
	for _, row := range []string{"", "file"} {
		path := filepath.Join(t.TempDir(), "change.json")
		data, _ := json.Marshal(change.Change{Row: row, Expect: []string{"A"}})
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
		t.Setenv("REACH_FAKE_CHANGE", path)
		whole, err := chooser("truth", "")
		if err != nil || !whole("A") || whole("B") {
			t.Fatalf("row %q: the whole rule must select exactly the expected tests: %v", row, err)
		}
		off, err := chooser("truth", "file")
		if err != nil || off("A") != (row != "file") {
			t.Fatalf("row %q with the file row off: %v", row, err)
		}
	}
}
