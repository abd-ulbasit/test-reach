package objects

// The table of one archive: every named symbol with its fingerprints. It depends on the archive
// alone, so it can be cached under the archive's hash. What can only be known with other
// archives (the name behind a symbol number of another package) is left as a dep and filled in
// when a program is assembled.

import (
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"strings"
)

// rawRef is a symbol pointed at: its name, or its key if it is file-local. Mid means the
// pointer has an offset, so a function could be entered in the middle.
type rawRef struct {
	Name string
	Key  bool
	Mid  bool
}

// dep is a symbol of another package known only by number.
type dep struct {
	Pkg string
	Idx uint32
	Mid bool
}

// rec is one fingerprint before the deps are filled in.
type rec struct {
	Sum  Hash
	Deps []dep
	Refs []rawRef
}

type rawSym struct {
	Key, Name              string
	Type                   uint8
	PkgInit                bool
	Size                   uint32
	Str                    string
	Code, Frame, Line, NoV rec
}

// def is what another package gets when it points at definition number i of this one.
type def struct {
	Name    string // "" if unnamed or numbered
	Content rec    // only for those
}

type table struct {
	GoVersion string
	Syms      []rawSym
	Defs      []def
	Foreign   []foreign
}

// numbered names carry a counter the compiler hands out in order, so one new literal renames
// all later ones. They are treated like unnamed data: known by content and by who shares them.
func numbered(name string) bool {
	return strings.Contains(name, "..stmp_") || strings.Contains(name, "..gobytes.") || strings.Contains(name, "..typeAssert.") || strings.Contains(name, "..interfaceSwitch.")
}

func unnamed(name string) bool { return name == "" || numbered(name) }

func newTable(a *archive, pkg string) (*table, error) {
	v, err := versionFor(a.goVersion)
	if err != nil {
		return nil, err
	}
	t := &table{GoVersion: a.goVersion, Foreign: a.foreign}
	for _, m := range a.objects {
		e := &encoder{o: m.obj, v: v, pkg: pkg, member: m.name, memo: map[int]*rec{}, depth: map[int]int{}}
		e.share()
		if err := e.table(t); err != nil {
			return nil, err
		}
	}
	return t, nil
}

func (e *encoder) table(t *table) error {
	o := e.o
	for i := range o.defs {
		y := &o.syms[i]
		if y.typ > e.v.lastKind {
			return damaged("symbol kind " + strconv.Itoa(int(y.typ)) + " is not in the table of this Go version")
		}
		debug := y.typ >= e.v.dwarfFrom && y.typ <= e.v.dwarfTo
		// Only definitions 0..nd-1 of the compiled package can be pointed at by number. An
		// archive has one such object; assembly objects have none.
		if i < o.nd {
			d := def{Name: y.name}
			if unnamed(y.name) && !debug {
				d.Name, d.Content = "", e.content(i)
				if y.name != "" {
					d.Content.Refs = append(d.Content.Refs, rawRef{})
				}
			}
			t.Defs = append(t.Defs, d)
		}
		// Debug data is dropped at link time (-w). Unnamed data reaches the program only
		// through whoever points at it, and is part of that symbol's fingerprint.
		if debug || unnamed(y.name) {
			continue
		}
		s := rawSym{Key: e.key(y), Name: y.name, Type: y.typ, PkgInit: y.flag2&e.v.pkgInit != 0, Size: y.size, Code: e.content(i), Str: e.typeString(i)}
		if y.typ == e.v.text || y.typ == e.v.textFIPS {
			var err error
			if s.Frame, s.Line, s.NoV, err = e.function(i); err != nil {
				return err
			}
		}
		t.Syms = append(t.Syms, s)
	}
	return e.err
}

func (e *encoder) key(y *objSym) string {
	if y.abi == abiStatic {
		// Two assembly files of one package may each have a file-local symbol of one name.
		return "static:" + e.pkg + ":" + e.member + ":" + y.name
	}
	return y.name + "<" + strconv.Itoa(int(y.abi)) + ">"
}

// share finds writable unnamed data that several places point at. Content alone does not say
// whether two pointers lead to one object or to two equal ones, and a write through one shows
// through the other only in the first case. The list of users is part of the object's identity.
func (e *encoder) share() {
	o := e.o
	type site struct {
		from int
		off  int32
	}
	users := map[int][]site{}
	for i := range o.defs {
		if t := o.syms[i].typ; t >= e.v.dwarfFrom && t <= e.v.dwarfTo {
			continue
		}
		for _, r := range o.relocs[i] {
			if k, ok := o.local(r.sym); ok && !r.sym.isZero() && k < o.defs && r.siz > 0 {
				if y := &o.syms[k]; unnamed(y.name) && y.typ >= e.v.writableFrom && y.typ <= e.v.writableTo {
					users[k] = append(users[k], site{i, r.off})
				}
			}
		}
	}
	labels := map[int]string{}
	var label func(i int) string
	label = func(i int) string {
		if y := &o.syms[i]; !unnamed(y.name) {
			return y.name
		}
		if l, ok := labels[i]; ok {
			return l
		}
		labels[i] = "cycle"
		var l []string
		for _, s := range users[i] {
			l = append(l, label(s.from)+"+"+strconv.Itoa(int(s.off)))
		}
		labels[i] = hashStrings(l)
		return labels[i]
	}
	e.shared = map[int]string{}
	for k, sites := range users {
		if len(sites) < 2 {
			continue
		}
		var l []string
		for _, s := range sites {
			l = append(l, label(s.from)+"+"+strconv.Itoa(int(s.off)))
		}
		e.shared[k] = hashStrings(l)
	}
}

// hashStrings hashes a set of strings in an order of its own.
func hashStrings(l []string) string {
	sorted := sortedCopy(l)
	sum := sha256.Sum256([]byte(strings.Join(sorted, "\x00")))
	return hex.EncodeToString(sum[:])
}
