package objects

// Turns a symbol into a byte stream that depends on what the symbol is and not on the numbers
// this build happened to give things, then hashes it. Every variable part is length-prefixed,
// so no two different symbols can produce one stream.

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/binary"
	"maps"
	"slices"
	"strconv"
	"strings"
)

type encoder struct {
	o           *object
	v           *version
	pkg, member string
	shared      map[int]string
	memo        map[int]*rec
	depth       map[int]int // unnamed symbols being encoded, by depth
	low         int         // lowest depth a cycle reached back to
	err         error
}

// stream gathers each dep and each ref once. A type hands on what all types below it point at, so
// with repeats the lists of one package of a cloud library grew to gigabytes.
type stream struct {
	bytes.Buffer
	deps  []dep
	place map[dep]int // where a dep stands in deps
	refs  map[rawRef]bool
}

// dep writes which of the deps is meant. Without the number, a pointer that moved from one dep to
// another one that is in the list too would leave the stream as it was.
func (s *stream) dep(d dep) {
	i, ok := s.place[d]
	if !ok {
		if s.place == nil {
			s.place = map[dep]int{}
		}
		i = len(s.deps)
		s.place[d], s.deps = i, append(s.deps, d)
	}
	s.num(int64(i))
}

func (s *stream) ref(r rawRef) {
	if s.refs == nil {
		s.refs = map[rawRef]bool{}
	}
	s.refs[r] = true
}

// take adds what another fingerprint, already written into the stream, points at.
func (s *stream) take(c rec) {
	for _, d := range c.Deps {
		s.dep(d)
	}
	for _, r := range c.Refs {
		s.ref(r)
	}
}

func (s *stream) str(v string) {
	s.WriteString(strconv.Itoa(len(v)))
	s.WriteByte(':')
	s.WriteString(v)
}

func (s *stream) num(v int64) { s.str(strconv.FormatInt(v, 10)) }

func (s *stream) rec() rec {
	return rec{Sum: sha256.Sum256(s.Bytes()), Deps: s.deps, Refs: slices.SortedFunc(maps.Keys(s.refs), compareRefs)}
}

func compareRefs(x, y rawRef) int {
	return cmp.Or(strings.Compare(x.Name, y.Name), cmp.Compare(bit(x.Key), bit(y.Key)), cmp.Compare(bit(x.Mid), bit(y.Mid)))
}

func bit(b bool) int {
	if b {
		return 1
	}
	return 0
}

func (e *encoder) fail(what string) {
	if e.err == nil {
		e.err = damaged(what)
	}
}

// ref writes the target of a pointer: always by name, or by content if it has none.
func (e *encoder) ref(s *stream, r symRef, mid bool) {
	o := e.o
	switch {
	case r.isZero():
		s.str("nil")
	case r.pkg == pkgBuiltin:
		if int(r.idx) >= len(e.v.builtins) {
			e.fail("builtin number " + strconv.Itoa(int(r.idx)) + " is not in the table of this Go version")
			return
		}
		b := e.v.builtins[r.idx]
		s.str(b.name)
		s.ref(rawRef{Name: b.name, Mid: mid})
	default:
		if i, ok := o.local(r); ok {
			e.localRef(s, i, mid)
			return
		}
		if name := o.refNames[r]; name != "" && !numbered(name) {
			s.str(name)
			s.ref(rawRef{Name: name, Mid: mid})
			return
		}
		s.str("dep")
		s.dep(dep{Pkg: strings.ReplaceAll(o.pkgs[r.pkg], "%2e", "."), Idx: r.idx, Mid: mid})
	}
}

func (e *encoder) localRef(s *stream, i int, mid bool) {
	y := &e.o.syms[i]
	if unnamed(y.name) && i < e.o.defs {
		c := e.content(i)
		s.str("=" + string(c.Sum[:]) + e.shared[i])
		s.take(c)
		return
	}
	if y.abi == abiStatic {
		s.str(e.key(y))
		s.ref(rawRef{Name: e.key(y), Key: true, Mid: mid})
		return
	}
	// The linker merges content-addressable symbols with equal content and reports one of
	// their names. So their content is written here too, or a change could hide behind a name
	// that was merged away.
	if i >= e.o.nd && i < e.o.nd+e.o.n64+e.o.nh {
		c := e.content(i)
		s.str("#" + string(c.Sum[:]))
		s.take(c)
	}
	// Only the name is written, for every kind of reference, so that two copies of one
	// duplicate symbol get one fingerprint. Which ABI is meant shows in the instructions.
	s.str(y.name)
	s.ref(rawRef{Name: y.name, Mid: mid})
}

// content is the fingerprint of the bytes of a definition and everything they point at.
func (e *encoder) content(i int) rec {
	if c, ok := e.memo[i]; ok {
		return *c
	}
	if d, ok := e.depth[i]; ok {
		e.low = min(e.low, d)
		var s stream
		s.str("cycle " + strconv.Itoa(len(e.depth)-d))
		return s.rec()
	}
	depth, outer := len(e.depth), e.low
	e.depth[i], e.low = depth, depth+1
	var s stream
	e.symbol(&s, i)
	delete(e.depth, i)
	c := s.rec()
	// A result that depends on where a cycle was entered is not reused: the stream must not
	// depend on which symbol was looked at first.
	if e.low > depth {
		e.memo[i] = &c
	}
	e.low = min(outer, e.low)
	return c
}

func (e *encoder) symbol(s *stream, i int) {
	y := &e.o.syms[i]
	s.Write([]byte{y.typ, y.flag, y.flag2 &^ e.v.marks})
	s.num(int64(y.size))
	s.num(int64(y.align))
	s.str(string(e.o.data[i]))
	for _, r := range e.o.relocs[i] {
		// Zero-size relocations write no bytes. They are notes to the linker (keep this,
		// initialise that first, this type is converted to an interface). They are counted
		// all the same, so no change can hide in one.
		s.Write(r.raw)
		e.ref(s, r.sym, r.add != 0)
	}
	for _, a := range e.o.auxs[i] {
		switch a.typ {
		case auxGotype, auxWasmImport, auxWasmType, auxSeh:
			s.num(int64(a.typ))
			e.ref(s, a.sym, false)
		}
	}
}

const (
	auxGotype = iota
	auxFuncInfo
	auxFuncdata
	auxDwarfInfo
	auxDwarfLoc
	auxDwarfRanges
	auxDwarfLines
	auxPcsp
	auxPcfile
	auxPcline
	auxPcinline
	auxPcdata
	auxWasmImport
	auxWasmType
	auxSeh
)

// auxData is the content of a symbol that must be in this object.
func (e *encoder) auxData(r symRef) []byte {
	if r.isZero() {
		return nil
	}
	i, ok := e.o.local(r)
	if !ok || i >= e.o.defs {
		e.fail("function table outside its object")
		return nil
	}
	return e.o.data[i]
}

func (e *encoder) u32(d []byte, at int) uint32 {
	if at < 0 || at+4 > len(d) {
		e.fail("short function information")
		return 0
	}
	return binary.LittleEndian.Uint32(d[at:])
}
