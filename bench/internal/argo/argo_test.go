package argo

import (
	"os"
	"path/filepath"
	"testing"

	"testreach/bench/internal/change"
)

// A file of the module cache is read-only until the study opens it.
func TestReadOnlyFileCanBeChanged(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "lib.go"), []byte("package lib\n"), 0o444); err != nil {
		t.Fatal(err)
	}
	edits := []change.Edit{{Op: change.Append, Path: "lib.go", New: "// x\n"}, {Op: change.Write, Path: "new.go", New: "package lib\n"}}
	if err := writable(root, touched(edits)); err != nil {
		t.Fatal(err)
	}
	undo, err := change.Apply(root, edits)
	if err != nil {
		t.Fatal(err)
	}
	if err := undo(); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(filepath.Join(root, "lib.go")); err != nil || string(data) != "package lib\n" {
		t.Fatal(string(data), err)
	}
}

func TestPassed(t *testing.T) {
	if !Passed("--- PASS: TestA (1s)\n", "TestA") || !Passed("--- SKIP: TestA (0s)\n", "TestA") ||
		Passed("--- PASS: TestAB (1s)\n", "TestA") || Passed("ok\n", "TestA") {
		t.Fatal("wrong reading of the test output")
	}
}
