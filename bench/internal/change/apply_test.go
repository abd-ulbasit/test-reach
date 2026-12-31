package change

import (
	"os"
	"path/filepath"
	"testing"
)

func tree(t *testing.T) (pristine, work string) {
	t.Helper()
	pristine, work = t.TempDir(), filepath.Join(t.TempDir(), "work")
	for name, content := range map[string]string{"a.txt": "one\ntwo\n", "dir/b.sh": "#!/bin/sh\n"} {
		p := filepath.Join(pristine, name)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(content), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("a.txt", filepath.Join(pristine, "link")); err != nil {
		t.Fatal(err)
	}
	if err := CopyTree(pristine, work); err != nil {
		t.Fatal(err)
	}
	return pristine, work
}

// unchanged fails when Sync had to repair anything.
func unchanged(t *testing.T, pristine, work, after string) {
	t.Helper()
	repaired, err := Sync(pristine, work)
	if err != nil || len(repaired) > 0 {
		t.Fatalf("after %s the tree differs: %v %v", after, repaired, err)
	}
}

func TestEveryEditIsUndoneExactly(t *testing.T) {
	edits := map[Op]Edit{
		Write:   {Op: Write, Path: "new/deep/x", New: "x"},
		Append:  {Op: Append, Path: "a.txt", New: "three\n"},
		Replace: {Op: Replace, Path: "a.txt", Old: "two", New: "2"},
		Sub:     {Op: Sub, Path: "a.txt", Off: 4, Old: "two", New: ""},
		Byte:    {Op: Byte, Path: "a.txt", Off: 0},
		Delete:  {Op: Delete, Path: "dir/b.sh"},
		Rename:  {Op: Rename, Path: "dir/b.sh", To: "dir/c.sh"},
		Copy:    {Op: Copy, Path: "a.txt", To: "dir/a.txt"},
		Chmod:   {Op: Chmod, Path: "dir/b.sh", Mode: 0o644},
		Link:    {Op: Link, Path: "link", To: "dir/b.sh"},
	}
	for op, e := range edits {
		pristine, work := tree(t)
		undo, err := Apply(work, []Edit{e})
		if err != nil {
			t.Fatalf("%s: %v", op, err)
		}
		changed := filepath.Join(t.TempDir(), "copy")
		if err := CopyTree(work, changed); err != nil {
			t.Fatal(err)
		}
		if repaired, _ := Sync(pristine, changed); len(repaired) == 0 {
			t.Fatalf("%s: Sync sees no difference, so it would prove nothing about undo", op)
		}
		if err := undo(); err != nil {
			t.Fatalf("%s: undo: %v", op, err)
		}
		unchanged(t, pristine, work, string(op))
	}
}

func TestFailedChangeLeavesNothing(t *testing.T) {
	pristine, work := tree(t)
	_, err := Apply(work, []Edit{{Op: Write, Path: "z", New: "z"}, {Op: Replace, Path: "a.txt", Old: "absent"}})
	if err == nil {
		t.Fatal("want an error")
	}
	unchanged(t, pristine, work, "a failed change")
	if _, err := Apply(work, []Edit{{Op: Write, Path: "../out", New: "z"}}); err == nil {
		t.Fatal("a path outside the tree must be refused")
	}
}

func TestSyncRepairsWhatATestLeft(t *testing.T) {
	pristine, work := tree(t)
	os.WriteFile(filepath.Join(work, "left"), nil, 0o644)
	os.Remove(filepath.Join(work, "link"))
	if repaired, err := Sync(pristine, work); err != nil || len(repaired) != 2 {
		t.Fatal(repaired, err)
	}
	unchanged(t, pristine, work, "the repair")
}
