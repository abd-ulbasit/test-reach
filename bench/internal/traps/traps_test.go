package traps

import (
	"path/filepath"
	"testing"

	"testreach/bench/internal/change"
)

// Every trap must still find the text it edits.
func TestEveryTrapApplies(t *testing.T) {
	source, err := filepath.Abs("../../projects/shop")
	if err != nil {
		t.Fatal(err)
	}
	tree := filepath.Join(t.TempDir(), "tree")
	if err := change.CopyTree(source, tree); err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, c := range Shop() {
		if seen[c.ID] {
			t.Errorf("two traps are called %s", c.ID)
		}
		seen[c.ID] = true
		undo, err := change.Apply(tree, c.Edits)
		if err != nil {
			t.Errorf("%s: %v", c.ID, err)
			continue
		}
		if err := undo(); err != nil {
			t.Fatal(err)
		}
	}
	if len(seen) < 45 {
		t.Errorf("only %d traps", len(seen))
	}
}
