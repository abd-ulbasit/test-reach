package merge

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"testreach/bench/internal/change"
	"testreach/bench/internal/run"
)

var list = []change.Change{{ID: "p-0"}, {ID: "p-1"}, {ID: "p-2"}, {ID: "p-3"}, {ID: "p-4"}}

func part(t *testing.T, n, of int, ids ...string) Part {
	t.Helper()
	dir := t.TempDir()
	data, _ := json.Marshal(list)
	os.WriteFile(filepath.Join(dir, "p-changes.json"), data, 0o644)
	head := map[string]string{"projects": "p", "part": strconv.Itoa(n) + "/" + strconv.Itoa(of), "tool": "a"}
	data, _ = json.Marshal(head)
	os.WriteFile(filepath.Join(dir, "header.json"), data, 0o644)
	var lines []string
	for _, id := range ids {
		line, _ := json.Marshal(run.Result{Change: change.Change{ID: id}, Status: "ok"})
		lines = append(lines, string(line))
	}
	os.WriteFile(filepath.Join(dir, "p.jsonl"), []byte(strings.Join(lines, "\n")), 0o644)
	p, err := Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func refused(t *testing.T, want string, parts ...Part) {
	t.Helper()
	if _, err := Check(parts); err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("got %v, want an error holding %q", err, want)
	}
}

func TestMerge(t *testing.T) {
	one, two := part(t, 1, 2, "p-0", "p-2", "p-4"), part(t, 2, 2, "p-1", "p-3")
	all, err := Check([]Part{two, one})
	if err != nil || len(all["p"]) != 5 {
		t.Fatal(all, err)
	}
	refused(t, "part 2 of 2 is missing", one)
	refused(t, "twice", one, one)
	refused(t, "p-3 has none", one, part(t, 2, 2, "p-1"))
	other := part(t, 2, 2, "p-1", "p-3")
	other.Header["tool"] = "b"
	refused(t, "differ in tool", one, other)
	changed := part(t, 2, 2, "p-1", "p-3")
	os.WriteFile(filepath.Join(changed.Dir, "p-changes.json"), []byte("[]"), 0o644)
	refused(t, "another list", one, changed)
}
