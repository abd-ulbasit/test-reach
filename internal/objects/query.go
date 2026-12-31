package objects

// The questions the rule asks about one program.

import (
	"maps"
	"slices"
	"strings"
	"sync"
)

// index is built on first use, so a Program read from a snapshot or made by hand works too.
type index struct {
	once      sync.Once
	functions map[string][]string // plain name -> keys
}

// PlainName is a function name without the ABI suffix the linker adds in a symbol table.
func PlainName(elfName string) string {
	if s, ok := strings.CutSuffix(elfName, ".abi0"); ok {
		return s
	}
	s, _ := strings.CutSuffix(elfName, ".abiinternal")
	return s
}

func (p *Program) keys(plain string) []string {
	if p.index == nil {
		p.index = &index{}
	}
	p.index.once.Do(func() {
		m := map[string][]string{}
		for key, l := range p.Symbols {
			if l[0].Kind == Func {
				n := PlainName(l[0].Name)
				m[n] = append(m[n], key)
			}
		}
		for _, k := range m {
			slices.Sort(k)
		}
		p.index.functions = m
	})
	return p.index.functions[plain]
}

// Has says whether the program has a function of this name, as its symbol table prints it.
func (p *Program) Has(functionName string) bool { return len(p.keys(PlainName(functionName))) > 0 }

// LinkerMade says whether the program has this name without any archive that defines it, such as
// the marks go:textfipsstart and go:textfipsend. Such a name has no content to compare: it is the
// same for every program that the same linker made.
func (p *Program) LinkerMade(functionName string) bool {
	_, found := slices.BinarySearch(p.Unresolved, PlainName(functionName))
	return found
}

// KeysNamed gives the keys of all functions behind a name of the symbol table.
func (p *Program) KeysNamed(functionName string) []string { return p.keys(PlainName(functionName)) }

// VarKey gives the key of a variable named as in Go or in -X: "import/path.name".
func (p *Program) VarKey(name string) (string, bool) {
	// The linker writes dots in the last element of an import path as %2e.
	names := []string{name}
	slash := strings.LastIndexByte(name, '/') + 1
	if dot := strings.LastIndexByte(name, '.'); dot > slash {
		names = append(names, name[:slash]+strings.ReplaceAll(name[slash:dot], ".", "%2e")+name[dot:])
	}
	for _, n := range names {
		for _, key := range []string{n + "<0>", n} {
			if l := p.Symbols[key]; len(l) > 0 && l[0].Kind != Func {
				return key, true
			}
		}
	}
	return "", false
}

const reachLimit = 5

// Reach says for every function which of the changed keys it can reach through Refs: data, and
// functions entered in the middle. It keeps the reachLimit smallest keys of each.
func (p *Program) Reach(changed map[string]bool) map[string][]string {
	users := map[string][]string{} // key -> keys that point at it
	for key, l := range p.Symbols {
		for i := range l {
			if l[i].Kind == TestList {
				continue // a test runs alone, chosen by name: the others in the list are no input
			}
			for _, r := range l[i].Refs {
				users[r] = append(users[r], key)
			}
		}
	}
	// Spread each changed key to everything that points at it. A symbol keeps the smallest
	// few and passes on only what it kept: the smallest few of a user are always among them.
	found := map[string][]string{}
	var queue []string
	queued := map[string]bool{}
	add := func(to, what string) {
		l := found[to]
		i, ok := slices.BinarySearch(l, what)
		if ok || i >= reachLimit {
			return
		}
		l = slices.Insert(l, i, what)
		found[to] = l[:min(len(l), reachLimit)]
		if !queued[to] {
			queued[to], queue = true, append(queue, to)
		}
	}
	for key, is := range changed {
		if is {
			for _, u := range users[key] {
				add(u, key)
			}
		}
	}
	for len(queue) > 0 {
		key := queue[len(queue)-1]
		queue, queued[key] = queue[:len(queue)-1], false
		for _, u := range users[key] {
			for _, what := range slices.Clone(found[key]) {
				add(u, what)
			}
		}
	}
	out := map[string][]string{}
	for key, l := range found {
		if s := p.Symbols[key]; s[0].Kind == Func {
			name := PlainName(s[0].Name)
			out[name] = append(out[name], l...)
		}
	}
	for name, l := range out {
		slices.Sort(l)
		l = slices.Compact(l)
		out[name] = l[:min(len(l), reachLimit)]
	}
	return out
}

// Unknown stands for a mention that no function can be named for.
const Unknown = "?"

// Callers gives the sorted plain names of all functions that mention the named function:
// directly, or through data they point at, such as a variable holding a func value. Unknown is
// in the list when some mention cannot be put on a function: a method table, or data no
// function points at. Calls made by reflection or an address computed by
// hand are not mentions and are not seen.
func (p *Program) Callers(name string) []string {
	targets := map[string]bool{}
	for _, k := range p.keys(PlainName(name)) {
		targets[k] = true
	}
	if len(targets) == 0 {
		return nil
	}
	users := map[string][]string{}
	var from []string // symbols that mention a target
	for key, l := range p.Symbols {
		mentions := false
		for i := range l {
			for _, r := range l[i].Refs {
				users[r] = append(users[r], key)
			}
			mentions = mentions || slices.ContainsFunc(l[i].Calls, func(c string) bool { return targets[c] })
		}
		if mentions {
			from = append(from, key)
		}
	}
	out := map[string]struct{}{}
	for _, key := range from {
		p.owners(key, users, out)
	}
	return slices.Sorted(maps.Keys(out))
}

// owners adds the functions that stand behind one mentioning symbol.
func (p *Program) owners(start string, users map[string][]string, out map[string]struct{}) {
	seen := map[string]bool{} // start may come round once more, which changes nothing
	queue := []string{start}
	found := false
	for len(queue) > 0 {
		key := queue[0]
		queue = queue[1:]
		s := p.Symbols[key][0]
		switch {
		case s.Kind == Func:
			out[PlainName(s.Name)], found = struct{}{}, true
			continue
		case s.Kind != Data || len(users[key]) == 0:
			out[Unknown] = struct{}{}
		}
		for _, u := range users[key] {
			if !seen[u] {
				seen[u] = true
				queue = append(queue, u)
			}
		}
	}
	if !found {
		out[Unknown] = struct{}{}
	}
}
