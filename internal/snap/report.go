package snap

// What differs between two snapshots, for people and for -json.

import (
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"

	"testreach/internal/objects"
)

// Report is all that differs between two snapshots.
type Report struct {
	OldCommit, NewCommit string
	Programs             map[string]*objects.Diff // programs in both
	OnlyOld, OnlyNew     []string                 // programs in one
	Tree, Build, Env     []string                 // names that differ
	EnvWhole             bool                     // one knows the whole environment and the other does not
	Tool                 bool
}

// Compare lists the differences.
func Compare(old, new *Snapshot) *Report {
	r := &Report{OldCommit: old.Commit, NewCommit: new.Commit, Programs: map[string]*objects.Diff{}, Tool: old.Tool != new.Tool, EnvWhole: old.EnvWhole != new.EnvWhole}
	for _, name := range slices.Sorted(maps.Keys(old.Programs)) {
		if p := new.Programs[name]; p != nil {
			r.Programs[name] = objects.Compare(old.Programs[name], p)
		} else {
			r.OnlyOld = append(r.OnlyOld, name)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(new.Programs)) {
		if old.Programs[name] == nil {
			r.OnlyNew = append(r.OnlyNew, name)
		}
	}
	r.Tree = differing(old.Tree, new.Tree, sameEntry)
	same := func(a, b string) bool { return a == b }
	r.Build, r.Env = differing(old.Build, new.Build, same), differing(old.Env, new.Env, same)
	return r
}

func sameEntry(a, b Entry) bool {
	return a.Type == b.Type && a.Exec == b.Exec && a.Size == b.Size && a.Hash == b.Hash && a.Target == b.Target && slices.Equal(a.Names, b.Names)
}

func differing[V any](a, b map[string]V, same func(V, V) bool) []string {
	var out []string
	for k, v := range a {
		if w, ok := b[k]; !ok || !same(v, w) {
			out = append(out, k)
		}
	}
	for k := range b {
		if _, ok := a[k]; !ok {
			out = append(out, k)
		}
	}
	slices.Sort(out)
	return out
}

var kindNames = map[objects.Kind]string{objects.Func: "func", objects.Data: "data", objects.Type: "type", objects.InitTask: "inittask", objects.TestList: "testlist"}

// Print writes a summary a person can read. At most `limit` names per line.
func (r *Report) Print(w io.Writer, limit int) {
	fmt.Fprintf(w, "old %s\nnew %s\n", r.OldCommit, r.NewCommit)
	list := func(what string, l []string) {
		if len(l) == 0 {
			return
		}
		more := ""
		if len(l) > limit {
			more = fmt.Sprintf(" ... and %d more", len(l)-limit)
		}
		fmt.Fprintf(w, "  %-28s %d: %s%s\n", what, len(l), strings.Join(l[:min(len(l), limit)], ", "), more)
	}
	if r.Tool {
		fmt.Fprintln(w, "reach itself or its settings differ")
	}
	list("build settings", r.Build)
	list("environment", r.Env)
	if r.EnvWhole {
		fmt.Fprintln(w, "only one snapshot knows the whole environment")
	}
	list("files and folders", r.Tree)
	list("programs only in old", r.OnlyOld)
	list("programs only in new", r.OnlyNew)
	for _, name := range slices.Sorted(maps.Keys(r.Programs)) {
		d := r.Programs[name]
		fmt.Fprintf(w, "program %s\n", name)
		groups := map[string][]string{}
		for _, c := range d.Changed {
			what := kindNames[c.Kind] + " " + c.How.String()
			groups[what] = append(groups[what], c.Name)
		}
		for _, what := range slices.Sorted(maps.Keys(groups)) {
			list(what, groups[what])
		}
		list("-X values", d.LinkVars)
		list("unexplained", d.Unexplained)
		for what, is := range []bool{d.InitOrder, d.GoDebug, d.GoVersion, d.Modules} {
			if is {
				fmt.Fprintln(w, "  "+[]string{"start-up order", "GODEBUG", "Go version", "module list"}[what]+" differs")
			}
		}
		if len(d.Changed) == 0 && len(d.LinkVars) == 0 && len(d.Unexplained) == 0 && !d.InitOrder && !d.GoDebug && !d.GoVersion && !d.Modules {
			fmt.Fprintln(w, "  no difference")
		}
	}
}
