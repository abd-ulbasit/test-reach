package objects

// A reader of the Go object format (cmd/internal/goobj/objfile.go) that checks every offset,
// count and index before use. A damaged file must give an error: a reader that stopped early
// would hand the rule a short table, and missing symbols look like symbols that did not change.

import (
	"encoding/binary"
	"errors"
	"fmt"
)

const (
	blkAutolib = iota
	blkPkgIdx
	blkFile
	blkSymdef
	blkHashed64def
	blkHasheddef
	blkNonpkgdef
	blkNonpkgref
	blkRefFlags
	blkHash64
	blkHash
	blkRelocIdx
	blkAuxIdx
	blkDataIdx
	blkReloc
	blkAux
	blkData
	blkRefName
	blkEnd
	nBlk
)

const (
	magic      = "\x00go120ld"
	headerSize = 8 + 8 + 4 + 4*nBlk
	symSize    = 21
	relocSize  = 23
	auxSize    = 9
)

// Predeclared package indices.
const (
	pkgNone = (1<<31 - 1) - iota
	pkgHashed64
	pkgHashed
	pkgBuiltin
	pkgSelf
)

const abiStatic = 0xffff

type symRef struct{ pkg, idx uint32 }

func (s symRef) isZero() bool { return s == symRef{} }

type objSym struct {
	name             string
	abi              uint16
	typ, flag, flag2 uint8
	size, align      uint32
}

type reloc struct {
	raw []byte // offset, size, type, addend: the 15 bytes before the target
	off int32
	siz uint8
	add int64
	sym symRef
}

type aux struct {
	typ uint8
	sym symRef
}

type object struct {
	b         []byte
	off       [nBlk]uint32
	nd, n64   int // definitions by kind of index
	nh, nn    int
	defs      int      // all definitions; syms[defs:] are references by name
	syms      []objSym //
	relocs    [][]reloc
	auxs      [][]aux
	data      [][]byte
	pkgs      []string
	files     []string
	refNames  map[symRef]string
	stringEnd uint32
}

var errDamaged = errors.New("damaged object file")

func damaged(what string) error { return fmt.Errorf("%w: %s", errDamaged, what) }

func (o *object) block(i int) []byte { return o.b[o.off[i]:o.off[i+1]] }

func (o *object) records(i, size int) (int, []byte, error) {
	b := o.block(i)
	if len(b)%size != 0 {
		return 0, nil, damaged(fmt.Sprintf("block %d is not a whole number of records", i))
	}
	return len(b) / size, b, nil
}

// str reads a (length, offset) pair. Strings live between the header and the first block.
func (o *object) str(p []byte) (string, error) {
	n, off := binary.LittleEndian.Uint32(p), binary.LittleEndian.Uint32(p[4:])
	if n == 0 {
		return "", nil
	}
	if off < headerSize || uint64(off)+uint64(n) > uint64(o.stringEnd) {
		return "", damaged("string outside the string area")
	}
	return string(o.b[off : off+n]), nil
}

func parseObject(b []byte) (*object, error) {
	if len(b) < headerSize || string(b[:8]) != magic {
		return nil, damaged("no object header")
	}
	o := &object{b: b}
	prev := uint32(headerSize)
	for i := range o.off {
		v := binary.LittleEndian.Uint32(b[20+4*i:])
		if v < prev || uint64(v) > uint64(len(b)) {
			return nil, damaged("block offsets out of order")
		}
		o.off[i], prev = v, v
	}
	if int(o.off[blkEnd]) != len(b) {
		return nil, damaged("bytes after the last block")
	}
	o.stringEnd = o.off[0]
	for _, f := range []func() error{o.parseStrings, o.parseSyms, o.parsePerSym, o.parseRefNames} {
		if err := f(); err != nil {
			return nil, err
		}
	}
	return o, nil
}

func (o *object) parseStrings() error {
	for _, t := range []struct {
		blk int
		dst *[]string
	}{{blkPkgIdx, &o.pkgs}, {blkFile, &o.files}} {
		n, b, err := o.records(t.blk, 8)
		if err != nil {
			return err
		}
		for i := range n {
			s, err := o.str(b[8*i:])
			if err != nil {
				return err
			}
			*t.dst = append(*t.dst, s)
		}
	}
	return nil
}

func (o *object) parseSyms() error {
	counts := []*int{&o.nd, &o.n64, &o.nh, &o.nn, new(int)}
	for k, blk := 0, blkSymdef; blk <= blkNonpkgref; k, blk = k+1, blk+1 {
		n, b, err := o.records(blk, symSize)
		if err != nil {
			return err
		}
		*counts[k] = n
		for i := range n {
			p := b[symSize*i:]
			name, err := o.str(p)
			if err != nil {
				return err
			}
			le := binary.LittleEndian
			o.syms = append(o.syms, objSym{name: name, abi: le.Uint16(p[8:]), typ: p[10], flag: p[11], flag2: p[12], size: le.Uint32(p[13:]), align: le.Uint32(p[17:])})
		}
	}
	o.defs = o.nd + o.n64 + o.nh + o.nn
	return nil
}

// spans reads an index block: for each definition, its slice of a record block. The slices must
// cover the record block exactly, so no record is without an owner.
func (o *object) spans(idxBlk, recBlk, size int) ([][]byte, error) {
	n, idx, err := o.records(idxBlk, 4)
	if err != nil {
		return nil, err
	}
	total, recs, err := o.records(recBlk, size)
	if err != nil {
		return nil, err
	}
	if o.defs == 0 && n == 0 && total == 0 {
		return nil, nil
	}
	if n != o.defs+1 || binary.LittleEndian.Uint32(idx) != 0 || binary.LittleEndian.Uint32(idx[4*o.defs:]) != uint32(total) {
		return nil, damaged("index block does not cover its records")
	}
	out := make([][]byte, o.defs)
	for i := range out {
		from, to := binary.LittleEndian.Uint32(idx[4*i:]), binary.LittleEndian.Uint32(idx[4*i+4:])
		if from > to || to > uint32(total) {
			return nil, damaged("index block out of order")
		}
		out[i] = recs[int(from)*size : int(to)*size]
	}
	return out, nil
}

func (o *object) parsePerSym() error {
	data, err := o.spans(blkDataIdx, blkData, 1)
	if err != nil {
		return err
	}
	relocs, err := o.spans(blkRelocIdx, blkReloc, relocSize)
	if err != nil {
		return err
	}
	auxs, err := o.spans(blkAuxIdx, blkAux, auxSize)
	if err != nil {
		return err
	}
	o.data = data
	o.relocs, o.auxs = make([][]reloc, o.defs), make([][]aux, o.defs)
	le := binary.LittleEndian
	for i := range o.defs {
		for p := relocs[i]; len(p) > 0; p = p[relocSize:] {
			r := reloc{raw: p[:15], off: int32(le.Uint32(p)), siz: p[4], add: int64(le.Uint64(p[7:])), sym: symRef{le.Uint32(p[15:]), le.Uint32(p[19:])}}
			if err := o.check(r.sym); err != nil {
				return err
			}
			o.relocs[i] = append(o.relocs[i], r)
		}
		for p := auxs[i]; len(p) > 0; p = p[auxSize:] {
			a := aux{p[0], symRef{le.Uint32(p[1:]), le.Uint32(p[5:])}}
			if err := o.check(a.sym); err != nil {
				return err
			}
			o.auxs[i] = append(o.auxs[i], a)
		}
	}
	return nil
}

// local gives the position in syms of a reference into this object.
func (o *object) local(s symRef) (int, bool) {
	i := int(s.idx)
	switch s.pkg {
	case pkgSelf:
	case pkgHashed64:
		i += o.nd
	case pkgHashed:
		i += o.nd + o.n64
	case pkgNone:
		i += o.nd + o.n64 + o.nh
	default:
		return 0, false
	}
	return i, true
}

// check refuses a reference that points nowhere. References into other packages can only be
// checked for the package number; the symbol number is checked when the program is assembled.
func (o *object) check(s symRef) error {
	if s.isZero() {
		return nil
	}
	if i, ok := o.local(s); ok {
		if i >= len(o.syms) {
			return damaged("reference outside the symbol table")
		}
		return nil
	}
	if s.pkg == pkgBuiltin || (s.pkg > 0 && int(s.pkg) < len(o.pkgs)) {
		return nil
	}
	return damaged("reference to a package that is not listed")
}

func (o *object) parseRefNames() error {
	n, b, err := o.records(blkRefName, 16)
	if err != nil {
		return err
	}
	o.refNames = make(map[symRef]string, n)
	for i := range n {
		p := b[16*i:]
		name, err := o.str(p[8:])
		if err != nil {
			return err
		}
		o.refNames[symRef{binary.LittleEndian.Uint32(p), binary.LittleEndian.Uint32(p[4:])}] = name
	}
	return nil
}
