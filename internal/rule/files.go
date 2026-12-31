package rule

import (
	"path"
	"path/filepath"
	"slices"
	"strings"

	"testreach/internal/record"
	"testreach/internal/snap"
)

// compareTree looks at every path that differs, folders included.
func (d *decider) compareTree(tests []*touched) {
	for _, t := range tests {
		for f := range t.files {
			for _, p := range d.inside(f) {
				d.read[p] = true
			}
		}
	}
	for _, p := range keysOf(d.in.Old.Tree, d.in.New.Tree) {
		if !sameEntry(d.in.Old, d.in.New, p, whole) {
			d.account(p)
		}
	}
}

// account decides about one changed path that may have no reader. This is where "nobody told us
// about this file" must end in running everything.
func (d *decider) account(p string) {
	if who, ok := d.unseenReader(p); ok {
		d.everyone(RowBuild, "%s is read by %s", p, who)
		return
	}
	if d.isFolder(p) {
		return // a folder only matters to those who list it, and its files are looked at one by one
	}
	switch {
	case d.compiled(p):
		d.note(RowFunc, p, "compiled into a recorded program, compared symbol by symbol")
	case d.read[p]:
		// the tests that read it get their reason in fileReasons
	case strings.HasSuffix(p, "_test.go"):
		d.note(RowUnread, p, "a Go test file that the Go tool left out of every recorded program, and nobody read it")
	default:
		for _, h := range d.in.Config.Harmless {
			if match(h.Path, p) {
				d.note(RowUnread, p, h.Why)
				return
			}
		}
		d.everyone(RowUnread, "%s changed, and nobody knows who reads it", p)
	}
}

// unseenReader names someone who reads the path without the recorder seeing it.
func (d *decider) unseenReader(p string) (string, bool) {
	for _, b := range d.in.Config.BuildInputs {
		if match(b, p) {
			return "the build", true
		}
	}
	for _, s := range d.in.Config.Servers {
		for _, f := range s.Files {
			if match(f, p) {
				return "the server " + s.Addr, true
			}
		}
	}
	return "", false
}

func (d *decider) isFolder(p string) bool {
	for _, s := range []*snap.Snapshot{d.in.Old, d.in.New} {
		if e, ok := s.Tree[p]; ok && e.Type != "dir" {
			return false
		}
	}
	return true
}

func (d *decider) compiled(p string) bool {
	for _, s := range []*snap.Snapshot{d.in.Old, d.in.New} {
		for _, files := range s.Compiled {
			if slices.Contains(files, p) {
				return true
			}
		}
	}
	return false
}

// view says which part of an entry a process can have seen.
type view int

const (
	whole view = iota
	content
	attributes
	names
	target
)

func viewOf(op record.Op) view {
	switch op {
	case record.Open:
		return content
	case record.Stat:
		return attributes
	case record.List:
		return names
	case record.Readlink, onTheWay:
		return target
	}
	return whole
}

func sameEntry(a, b *snap.Snapshot, p string, v view) bool {
	x, okX := a.Tree[p]
	y, okY := b.Tree[p]
	if okX != okY || x.Type != y.Type {
		return false
	}
	switch v {
	case content:
		return x.Hash == y.Hash && x.Target == y.Target
	case attributes:
		return x.Exec == y.Exec && x.Size == y.Size && x.Target == y.Target
	case names:
		return slices.Equal(x.Names, y.Names)
	case target:
		return x.Target == y.Target
	}
	return x.Exec == y.Exec && x.Size == y.Size && x.Hash == y.Hash && x.Target == y.Target && slices.Equal(x.Names, y.Names)
}

// inside gives the paths of a use that lie in the source tree, relative to it: the path as it was
// asked for, and the place where it really led.
func (d *decider) inside(f fileUse) []string {
	var out []string
	for _, p := range []string{f.path, f.real} {
		if r, ok := d.relative(p); ok && !slices.Contains(out, r) {
			out = append(out, r)
		}
	}
	return out
}

func (d *decider) relative(p string) (string, bool) {
	if p == "" {
		return "", false
	}
	r, err := filepath.Rel(d.in.Old.Root, p)
	if err != nil || r == ".." || strings.HasPrefix(r, "../") {
		return "", false
	}
	return filepath.ToSlash(r), true
}

var fileRow = map[record.Op]Row{record.List: RowFolder, record.Readlink: RowLink, onTheWay: RowLink}

func (d *decider) fileReasons(t *touched) []Reason {
	var out []Reason
	for f := range t.files {
		row := fileRow[f.op]
		if row == "" {
			row = RowFile
		}
		for _, p := range d.inside(f) {
			if !sameEntry(d.in.Old, d.in.New, p, viewOf(f.op)) {
				out = append(out, Reason{row, p})
			}
		}
		if r, ok := d.unexplained(f); ok {
			out = append(out, r)
		}
	}
	return out
}

// unexplained deals with what the comparison of the trees cannot speak for. What counts is the
// place where a path led: a link in the tree says nothing about the file behind it.
func (d *decider) unexplained(f fileUse) (Reason, bool) {
	if f.made {
		return Reason{}, false // a recorded process wrote it, so it follows from what that one used
	}
	p, ok := d.relative(f.real)
	if !ok {
		return d.outside(f)
	}
	old, known := d.in.Old.Tree[p]
	switch {
	case f.missing:
		return Reason{RowFile, p}, d.exists(p)
	case !known:
		return Reason{RowUnknown, p + " was read, but it is not part of the source tree and nothing recorded made it"}, true
	case !d.in.OtherBuild && f.sha != "" && f.sha != old.Hash:
		return Reason{RowUnknown, p + " had other content when recorded than in the old snapshot"}, true
	}
	return Reason{}, false
}

// exists tells whether a path of the source tree is there now. The tree leaves out what git
// ignores, but the lists of names in its folders do not.
func (d *decider) exists(p string) bool {
	tree := d.in.New.Tree
	if _, ok := tree[p]; ok {
		return true
	}
	for p != "." {
		folder := path.Dir(p)
		if e, ok := tree[folder]; ok {
			return e.Type == "link" || slices.Contains(e.Names, path.Base(p))
		}
		p = folder
	}
	return true // the tree does not even have its top folder
}

// outside compares a file that is not in the source tree. The path as it was asked for is what
// counts, because a link on the way may lead to another file now.
func (d *decider) outside(f fileUse) (Reason, bool) {
	if d.in.Config.Outside != "" || f.op == onTheWay {
		return Reason{}, false
	}
	p := f.path
	if _, inside := d.relative(p); inside {
		p = f.real // the links in the tree have been compared
	}
	sha, there := d.in.Outside(p)
	switch {
	case f.missing && !there:
		return Reason{}, false
	case f.missing || !there:
		return Reason{RowFile, p + " (outside the source tree)"}, true
	case f.op != record.Open && f.op != record.Exec:
		return Reason{RowUnknown, p + " (outside the source tree) was looked at, and what was seen is not recorded"}, true
	}
	return Reason{RowFile, p + " (outside the source tree)"}, sha != f.sha
}
