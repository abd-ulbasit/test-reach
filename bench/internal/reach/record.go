package reach

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// record holds the parts of a recording the generator aims with. It never decides a verdict.
type record struct {
	Version int
	Procs   []struct {
		Hit   []string
		Files []struct {
			Path, Real string
			Links      []struct{ Path, Target string }
			Missing    bool
			Made       bool
		}
		Env []struct{ Name string }
	}
}

// Usage is what the recorded tests used. Files are relative to the recorded tree.
type Usage struct {
	Funcs   []string
	Files   []string // opened or looked at
	Missing []string // looked for and not found
	Linked  []string // reached through a link
	Env     []string
}

// ReadUsage collects the recordings in dirs. Files it cannot read as a record are ignored:
// a poor aim costs changes that break nothing, never a wrong verdict.
func ReadUsage(tree string, dirs ...string) (Usage, error) {
	sets := map[string]map[string]bool{}
	add := func(kind, value string) {
		if sets[kind] == nil {
			sets[kind] = map[string]bool{}
		}
		sets[kind][value] = true
	}
	for _, dir := range dirs {
		err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			data, err := os.ReadFile(path)
			var r record
			if err == nil && json.Unmarshal(data, &r) == nil && r.Version > 0 {
				collect(tree, r, add)
			}
			return err
		})
		if err != nil {
			return Usage{}, err
		}
	}
	return Usage{Funcs: keys(sets["func"]), Files: keys(sets["file"]), Missing: keys(sets["missing"]),
		Linked: keys(sets["linked"]), Env: keys(sets["env"])}, nil
}

func collect(tree string, r record, add func(kind, value string)) {
	inside := func(kind, path string) {
		if rel, ok := strings.CutPrefix(path, tree+"/"); ok {
			add(kind, rel)
		}
	}
	for _, p := range r.Procs {
		for _, f := range p.Hit {
			add("func", f)
		}
		for _, e := range p.Env {
			add("env", e.Name)
		}
		for _, f := range p.Files {
			switch {
			case f.Made:
			case f.Missing:
				inside("missing", f.Path)
			case len(f.Links) > 0:
				inside("linked", f.Real)
			default:
				inside("file", f.Real)
			}
		}
	}
}

func keys(set map[string]bool) []string {
	var out []string
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
