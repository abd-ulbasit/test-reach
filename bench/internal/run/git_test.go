package run

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"testreach/bench/internal/change"
)

func TestEveryVersionIsACommitAndUndoGoesBack(t *testing.T) {
	pristine, tree := t.TempDir(), filepath.Join(t.TempDir(), "tree")
	os.WriteFile(filepath.Join(pristine, ".gitignore"), []byte("*.dat\n"), 0o644)
	if err := change.CopyTree(pristine, tree); err != nil {
		t.Fatal(err)
	}
	if err := newRepository(tree); err != nil {
		t.Fatal(err)
	}
	listed := func() string {
		cmd := exec.Command("git", "ls-files")
		cmd.Dir = tree
		out, err := cmd.Output()
		if err != nil {
			t.Fatal(err)
		}
		return strings.Join(strings.Fields(string(out)), " ")
	}
	undo, err := change.Apply(tree, []change.Edit{{Op: change.Write, Path: "new.dat", New: "x"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := commit(tree, "change"); err != nil || listed() != ".gitignore new.dat" {
		t.Fatalf("a new file that .gitignore names must be in the commit: %v %q", err, listed())
	}
	if err := undo(); err != nil {
		t.Fatal(err)
	}
	if err := backToBase(tree); err != nil || listed() != ".gitignore" {
		t.Fatal(err, listed())
	}
	if repaired, err := change.Sync(pristine, tree); err != nil || len(repaired) > 0 {
		t.Fatal(repaired, err)
	}
	if _, err := os.Stat(filepath.Join(tree, ".git")); err != nil {
		t.Fatal("Sync must leave the repository alone:", err)
	}
}
