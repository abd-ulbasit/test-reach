package objects

// Turns a symbol into a byte stream that depends on what the symbol is and not on the numbers
// this build happened to give things, then hashes it. Every variable part is length-prefixed,
// so no two different symbols can produce one stream.

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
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

type stream struct {
	bytes.Buffer
	deps []dep
	refs []rawRef
}

func (s *stream) str(v string) {
	s.WriteString(strconv.Itoa(len(v)))
	s.WriteByte(':')
	s.WriteString(v)
}

func (s *stream) num(v int64) { s.str(strconv.FormatInt(v, 10)) }

func (s *stream) rec() rec { return rec{Sum: sha256.Sum256(s.Bytes()), Deps: s.deps, Refs: s.refs} }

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
		s.refs = append(s.refs, rawRef{Name: b.name, Mid: mid})
	default:
		if i, ok := o.local(r); ok {
			e.localRef(s, i, mid)
			return
		}
		if name := o.refNames[r]; name != "" && !numbered(name) {
			s.str(name)
			s.refs = append(s.refs, rawRef{Name: name, Mid: mid})
			return
		}
		s.str("dep")
		s.deps = append(s.deps, dep{Pkg: strings.ReplaceAll(o.pkgs[r.pkg], "%2e", "."), Idx: r.idx, Mid: mid})
	}
}

func (e *encoder) localRef(s *stream, i int, mid bool) {
	y := &e.o.syms[i]
	if unnamed(y.name) && i < e.o.defs {
		c := e.content(i)
		s.str("=" + string(c.Sum[:]) + e.shared[i])
		s.deps = append(s.deps, c.Deps...)
		s.refs = append(s.refs, c.Refs...)
		return
	}
	if y.abi == abiStatic {
		s.str(e.key(y))
		s.refs = append(s.refs, rawRef{Name: e.key(y), Key: true, Mid: mid})
		return
	}
	// The linker merges content-addressable symbols with equal content and reports one of
	// their names. So their content is written here too, or a change could hide behind a name
	// that was merged away.
	if i >= e.o.nd && i < e.o.nd+e.o.n64+e.o.nh {
		c := e.content(i)
		s.str("#" + string(c.Sum[:]))
		s.deps = append(s.deps, c.Deps...)
		s.refs = append(s.refs, c.Refs...)
	}
	// Only the name is written, for every kind of reference, so that two copies of one
	// duplicate symbol get one fingerprint. Which ABI is meant shows in the instructions.
	s.str(y.name)
	s.refs = append(s.refs, rawRef{Name: y.name, Mid: mid})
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
