//go:build linux && (arm64 || amd64)

package trace

import "slices"

type kind int

const (
	kOpen     kind = iota // flags in argument 2
	kOpen2                // flags in a struct at argument 2
	kCreat                // open for writing
	kStat                 // follows a link
	kLstat                // does not
	kStatAt               // follows unless the flags say no
	kLink                 // reads a link
	kList                 // getdents
	kExec                 //
	kConnect              //
	kSendto               //
	kSendmsg              //
	kSendmmsg             //
	kListen               //
	kRename               //
	kHard                 // hard link
	kSymlink              //
	kRemove               //
	kMkdir                //
	kChange               // truncate
	kClone                //
	kWatch                // asks to be told of changes
	kStrange              // something we do not follow
)

// call says where a system call keeps its names. An argument index of -1 means the call
// has none; a folder index of -1 means names are relative to the current folder.
type call struct {
	name        string
	kind        kind
	dir, path   int
	dir2, path2 int
	flags       int
}

func at(n string, k kind, dir, path int) call { return call{n, k, dir, path, -1, -1, -1} }
func atf(n string, k kind, dir, path, flags int) call {
	return call{n, k, dir, path, -1, -1, flags}
}
func plain(n string, k kind, path int) call { return at(n, k, -1, path) }
func two(n string, k kind, dir, path, dir2, path2 int) call {
	return call{n, k, dir, path, dir2, path2, -1}
}
func strange(n string) call { return call{n, kStrange, -1, -1, -1, -1, -1} }

func tracedNumbers() []uint64 {
	out := make([]uint64, 0, len(syscalls))
	for nr := range syscalls {
		out = append(out, nr)
	}
	slices.Sort(out)
	return out
}

// harmlessNew: from 424 on, all processors have the same numbers.
var harmlessNew = [][2]uint64{{424, 424}, {434, 436}, {440, 441}, {444, 451}, {453, 456}, {462, 462}}
