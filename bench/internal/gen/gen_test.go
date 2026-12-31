package gen

import (
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"testreach/bench/internal/change"
)

func config(t *testing.T, seed int64) Config {
	t.Helper()
	source, err := filepath.Abs("../../projects/shop")
	if err != nil {
		t.Fatal(err)
	}
	tree := filepath.Join(t.TempDir(), "tree")
	if err := change.CopyTree(source, tree); err != nil {
		t.Fatal(err)
	}
	return Config{Project: "shop", Tree: tree, Patterns: []string{"./cmd/...", "./e2e"}, Seed: seed,
		OtherEnv: map[string]string{"SHOP_REGION": "us"}, TestEnv: []string{"SHOP_CURRENCY"},
		LinkDirs: []string{"fixtures"}}
}

func generate(t *testing.T, cfg Config, n int) []change.Change {
	t.Helper()
	list, usedUp, err := Generate(cfg, n)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != n {
		t.Fatalf("%d changes, want %d (used up: %v)", len(list), n, usedUp)
	}
	return list
}

func TestSameSeedSameChanges(t *testing.T) {
	cfg := config(t, 7)
	a, b := generate(t, cfg, 60), generate(t, cfg, 60)
	if !reflect.DeepEqual(a, b) {
		t.Fatal("the same seed gave other changes")
	}
	if longer := generate(t, cfg, 80); !reflect.DeepEqual(longer[:60], a) {
		t.Fatal("a longer run does not start with the shorter one")
	}
	cfg.Seed = 8
	if reflect.DeepEqual(a, generate(t, cfg, 60)) {
		t.Fatal("another seed gave the same changes")
	}
}

func TestEveryKindAppearsAndGroupsHaveTheirShare(t *testing.T) {
	list := generate(t, config(t, 1), 300)
	count := map[string]int{}
	for _, c := range list {
		count[c.Kind]++
	}
	for _, k := range kinds() {
		if count[k.name] == 0 {
			t.Errorf("kind %q never appears", k.name)
		}
	}
	for group, names := range Groups {
		n := 0
		for _, name := range names {
			n += count[name]
		}
		if share := float64(n) / float64(len(list)); share < 0.15 {
			t.Errorf("%s: share %.3f, want at least 0.15 (%v)", group, share, count)
		}
	}
}

func TestWeightsAddUp(t *testing.T) {
	sum := 0
	var names []string
	for _, k := range kinds() {
		sum += k.weight
		names = append(names, k.name)
	}
	if sum != 100 {
		t.Errorf("weights add up to %d", sum)
	}
	for _, g := range Groups {
		for _, name := range g {
			if !slices.Contains(names, name) {
				t.Errorf("group names unknown kind %q", name)
			}
		}
	}
}

func TestEveryChangeAppliesAndUndoes(t *testing.T) {
	cfg := config(t, 3)
	pristine := config(t, 0).Tree
	for _, c := range generate(t, cfg, 200) {
		undo, err := change.Apply(cfg.Tree, c.Edits)
		if err != nil {
			t.Fatalf("%s %s: %v", c.ID, c.Kind, err)
		}
		if err := undo(); err != nil {
			t.Fatal(err)
		}
		if repaired, err := change.Sync(pristine, cfg.Tree); err != nil || len(repaired) > 0 {
			t.Fatalf("%s %s left %v %v", c.ID, c.Kind, repaired, err)
		}
	}
}
