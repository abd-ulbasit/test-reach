package gen

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"testreach/bench/internal/change"
)

// isData says whether a file is something a test could read at run time.
func (s *source) isData(rel string) bool {
	base := path.Base(rel)
	if s.cfg.Dir != "" {
		rel = strings.TrimPrefix(rel, s.cfg.Dir+"/")
	}
	switch {
	case strings.HasSuffix(rel, ".go"), strings.HasSuffix(rel, ".s"), base == "go.mod", base == "go.sum":
		return false
	case strings.HasPrefix(rel, ".git"), strings.HasPrefix(rel, "vendor/"):
		return false
	}
	// In a large tree only test data is worth aiming at without a recording.
	return len(s.files) < 500 || strings.Contains(rel, "testdata/")
}

func (s *source) dataFile() (string, bool) {
	var all, used []string
	for _, f := range s.files {
		if !s.isData(f) {
			continue
		}
		all = append(all, f)
		if slices.Contains(s.cfg.Usage.Files, f) || slices.Contains(s.cfg.Usage.Linked, f) {
			used = append(used, f)
		}
	}
	return pick(s, all, used, 80)
}

func (s *source) read(rel string) []byte {
	data, err := os.ReadFile(filepath.Join(s.cfg.Tree, rel))
	if err != nil {
		return nil
	}
	return data
}

// edited changes one line of a text file, or one byte of another file.
func (s *source) edited(f, what string) *change.Change {
	data := s.read(f)
	if len(data) == 0 {
		return nil
	}
	if slices.ContainsFunc(data, func(b byte) bool { return b == 0 || b > 126 }) {
		i := s.rng.IntN(len(data))
		return &change.Change{Sub: what, Where: f, Desc: fmt.Sprintf("byte %d changed", i),
			Edits: []change.Edit{{Op: change.Byte, Path: f, Off: i}}}
	}
	lines := strings.SplitAfter(string(data), "\n")
	i := s.rng.IntN(len(lines))
	offset := len(strings.Join(lines[:i], ""))
	old := lines[i]
	text := strings.TrimRight(old, "\n")
	if strings.TrimSpace(text) == "" {
		return nil
	}
	next, ok := s.otherLine(text)
	if !ok {
		return nil
	}
	if next != "" {
		next += old[len(text):]
	}
	return &change.Change{Sub: what, Where: fmt.Sprintf("%s:%d", f, i+1), Desc: clip(old) + "  =>  " + clip(next),
		Edits: []change.Edit{{Op: change.Sub, Path: f, Off: offset, Old: old, New: next}}}
}

var digit = regexp.MustCompile(`[0-9]`)

// otherLine is one of five ways to change a line: "" removes it.
func (s *source) otherLine(text string) (string, bool) {
	switch s.rng.IntN(5) {
	case 0:
		return "", true
	case 1:
		return text + "x", true
	case 2:
		return text + "\n" + text, true
	case 3:
		at := digit.FindStringIndex(text)
		if at == nil {
			return "", false
		}
		d := (text[at[0]]-'0'+1)%10 + '0'
		return text[:at[0]] + string(d) + text[at[1]:], true
	}
	upper := strings.ToUpper(text)
	return upper, upper != text
}

func dataChanged(s *source) *change.Change {
	f, ok := s.dataFile()
	if !ok {
		return nil
	}
	return s.edited(f, "content")
}

func dataDeleted(s *source) *change.Change {
	f, ok := s.dataFile()
	if !ok {
		return nil
	}
	return &change.Change{Sub: "deleted", Where: f, Desc: "deleted", Edits: []change.Edit{{Op: change.Delete, Path: f}}}
}

func dataRenamed(s *source) *change.Change {
	f, ok := s.dataFile()
	if !ok {
		return nil
	}
	to := path.Join(path.Dir(f), "zz-"+path.Base(f))
	return &change.Change{Sub: "renamed", Where: f, Desc: "renamed to " + to,
		Edits: []change.Edit{{Op: change.Rename, Path: f, To: to}}}
}

// dataAdded adds a file: one that a test looked for and did not find, or a copy of a
// neighbour under a new name, which a folder listing will see.
func dataAdded(s *source) *change.Change {
	missing, ok := pick(s, s.cfg.Usage.Missing, nil, 0)
	if ok && s.rng.IntN(100) < 30 {
		if _, err := os.Lstat(filepath.Join(s.cfg.Tree, missing)); !os.IsNotExist(err) {
			return nil
		}
		return &change.Change{Sub: "was looked for", Where: missing, Desc: "created, holding {}",
			Edits: []change.Edit{{Op: change.Write, Path: missing, New: "{}\n"}}}
	}
	f, ok := s.dataFile()
	if !ok {
		return nil
	}
	name := []string{"zz-", "00-"}[s.rng.IntN(2)] + path.Base(f)
	to := path.Join(path.Dir(f), name)
	return &change.Change{Sub: "copy of a neighbour", Where: to, Desc: "copy of " + path.Base(f) + " under a new name",
		Edits: []change.Edit{{Op: change.Copy, Path: f, To: to}}}
}

func (s *source) embedded() []string {
	var out []string
	for _, p := range slices.Concat(s.main, s.libs) {
		for _, e := range p.EmbedFiles {
			out = append(out, s.rel(filepath.Join(p.Dir, e)))
		}
	}
	return out
}

func embedChanged(s *source) *change.Change {
	f, ok := pick(s, s.embedded(), nil, 0)
	if !ok {
		return nil
	}
	return s.edited(f, "embedded")
}

func embedAdded(s *source) *change.Change {
	f, ok := pick(s, s.embedded(), nil, 0)
	if !ok {
		return nil
	}
	name := []string{"zz", "00", "aa", "new"}[s.rng.IntN(4)] + "-" + path.Base(f)
	to := path.Join(path.Dir(f), name)
	return &change.Change{Sub: "next to embedded files", Where: to, Desc: "copy of " + path.Base(f) + " under a new name",
		Edits: []change.Edit{{Op: change.Copy, Path: f, To: to}}}
}

// linkTargets are the data files a test can reach through a link: one in the tree, one seen
// in a recording, or one the test makes into a folder the project names.
func (s *source) linkTargets() []string {
	out := slices.Clone(s.cfg.Usage.Linked)
	if s.cfg.OnlyUsed {
		slices.Sort(out)
		return slices.Compact(out)
	}
	var roots []string
	for _, l := range s.links {
		if target, err := filepath.EvalSymlinks(filepath.Join(s.cfg.Tree, l)); err == nil {
			if tree, err := filepath.EvalSymlinks(s.cfg.Tree); err == nil {
				if rel, ok := within(tree, target); ok {
					roots = append(roots, filepath.ToSlash(rel))
				}
			}
		}
	}
	roots = append(roots, s.cfg.LinkDirs...)
	for _, f := range s.files {
		for _, r := range roots {
			if s.isData(f) && (f == r || strings.HasPrefix(f, r+"/")) {
				out = append(out, f)
				break
			}
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

func behindLink(s *source) *change.Change {
	f, ok := pick(s, s.linkTargets(), nil, 0)
	if !ok {
		return nil
	}
	return s.edited(f, "content of the target")
}

// retarget points an existing link to a neighbour of its target.
func retarget(s *source) *change.Change {
	link, ok := pick(s, s.usedLinks(), nil, 0)
	if !ok {
		return nil
	}
	old, err := os.Readlink(filepath.Join(s.cfg.Tree, link))
	if err != nil || filepath.IsAbs(old) {
		return nil
	}
	dir := path.Join(path.Dir(link), path.Dir(old))
	entries, err := os.ReadDir(filepath.Join(s.cfg.Tree, dir))
	if err != nil {
		return nil
	}
	var other []string
	for _, e := range entries {
		if e.Name() != path.Base(old) && e.Type()&fs.ModeSymlink == 0 {
			other = append(other, path.Join(path.Dir(old), e.Name()))
		}
	}
	to, ok := pick(s, other, nil, 0)
	if !ok {
		return nil
	}
	return &change.Change{Sub: "retargeted", Where: link, Desc: old + "  =>  " + to,
		Edits: []change.Edit{{Op: change.Link, Path: link, To: to}}}
}

// usedLinks are all links, or with OnlyUsed those that point to or into what a test read.
func (s *source) usedLinks() []string {
	if !s.cfg.OnlyUsed {
		return s.links
	}
	read := slices.Concat(s.cfg.Usage.Files, s.cfg.Usage.Linked)
	var out []string
	for _, l := range s.links {
		old, err := os.Readlink(filepath.Join(s.cfg.Tree, l))
		if err != nil || filepath.IsAbs(old) {
			continue
		}
		target := path.Join(path.Dir(l), old)
		if slices.ContainsFunc(read, func(f string) bool { return f == target || strings.HasPrefix(f, target+"/") }) {
			out = append(out, l)
		}
	}
	return out
}

func envValue(s *source) *change.Change {
	var names []string
	for n := range s.cfg.OtherEnv {
		names = append(names, n)
	}
	slices.Sort(names)
	name, ok := pick(s, names, nil, 0)
	if !ok {
		return nil
	}
	value := []string{s.cfg.OtherEnv[name], "zz", ""}[s.rng.IntN(3)]
	return &change.Change{Sub: "stable variable", Where: name, Desc: name + "=" + value,
		Env: map[string]string{name: value}}
}

func execBit(s *source) *change.Change {
	var all []string
	for _, f := range s.files {
		if info, err := os.Lstat(filepath.Join(s.cfg.Tree, f)); err == nil && info.Mode()&0o111 != 0 && s.isData(f) {
			all = append(all, f)
		}
	}
	f, ok := pick(s, all, nil, 0)
	if !ok {
		return nil
	}
	return &change.Change{Sub: "removed", Where: f, Desc: "mode 0644",
		Edits: []change.Edit{{Op: change.Chmod, Path: f, Mode: 0o644}}}
}
