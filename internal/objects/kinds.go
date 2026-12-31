package objects

// Symbol kind numbers, flags and builtin references are private to the Go toolchain and move
// between releases. Reading a file with the wrong table would give a wrong name or kind and
// could make two different things look equal, so only versions listed here are read.

import (
	"fmt"
	"regexp"
)

type builtin struct {
	name string
	abi  int
}

type version struct {
	builtins []builtin
	// cmd/internal/objabi/symkind.go. The same in go1.26.12 and go1.27.5.
	text, textFIPS     uint8
	writableFrom       uint8 // SNOPTRDATA ..
	writableTo         uint8 // .. STLSBSS
	dwarfFrom, dwarfTo uint8 // debug data, dropped by the linker with -w
	lastKind           uint8
	// cmd/internal/goobj/objfile.go, Sym.Flag2. marks are bits that only tell the linker what
	// to keep or allow. Copies of one name in two packages differ in them, and what they lead to
	// is visible in the linker's list of kept names.
	marks, pkgInit uint8
}

var kinds = version{
	text: 1, textFIPS: 2, writableFrom: 5, writableTo: 11, dwarfFrom: 12, dwarfTo: 21, lastKind: 25, pkgInit: 1 << 3,
}

const (
	usedInIface = 1 << 0
	linkname    = 1 << 4
	linknameStd = 1 << 5 // Go 1.27 only; in 1.26 this bit is ABIWrapper, which counts
)

var versionRe = regexp.MustCompile(`^go1\.(\d+)(\.\d+|rc\d+)?$`)

func versionFor(goVersion string) (*version, error) {
	v := kinds
	m := versionRe.FindStringSubmatch(goVersion)
	switch {
	case m != nil && m[1] == "26":
		v.builtins, v.marks = builtins126[:], usedInIface|linkname
	case m != nil && m[1] == "27":
		v.builtins, v.marks = builtins127[:], usedInIface|linkname|linknameStd
	default:
		return nil, fmt.Errorf("object file written by %q: only go1.26 and go1.27 have a tested table", goVersion)
	}
	return &v, nil
}
