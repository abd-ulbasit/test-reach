package arm

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sort"
)

// IndexVersion changes when the meaning of an index changes.
const IndexVersion = 1

// Suffix is added to the armed program's path to get its index.
const Suffix = ".reach"

// mark ends every armed program, followed by the hash of the original in hex.
const mark = "\nREACHARMED1\n"

// Func is one function of the program.
type Func struct {
	Addr  uint64
	Names []string // every name at this address
	Orig  []byte   `json:",omitempty"` // bytes under the trap, nil if it has no trap
}

// Index is what the recorder needs to know about one armed program.
type Index struct {
	Version     int
	Arch        string
	SHA256      string // of the original
	ArmedSHA256 string
	GoVersion   string
	Main        string
	TextID      string
	Entry       uint64
	TextEnd     uint64
	Funcs       []Func // sorted by address
	NoTrap      []string
	Vars        map[string]uint64 // addresses of the variables the recorder reads
}

// At returns the function that holds addr, or -1.
func (ix *Index) At(addr uint64) int {
	if len(ix.Funcs) == 0 || addr >= ix.TextEnd {
		return -1
	}
	return sort.Search(len(ix.Funcs), func(i int) bool { return ix.Funcs[i].Addr > addr }) - 1
}

// Entries returns the function that starts at addr, or -1.
func (ix *Index) Entries(addr uint64) int {
	if i := ix.At(addr); i >= 0 && ix.Funcs[i].Addr == addr {
		return i
	}
	return -1
}

// Load reads an index file.
func Load(path string) (*Index, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("load index: %w", err)
	}
	defer f.Close()
	var ix Index
	d := json.NewDecoder(f)
	d.DisallowUnknownFields()
	if err := d.Decode(&ix); err != nil {
		return nil, fmt.Errorf("load index %s: %w", path, err)
	}
	if ix.Version != IndexVersion {
		return nil, fmt.Errorf("load index %s: version %d, want %d", path, ix.Version, IndexVersion)
	}
	return &ix, nil
}

// Original returns the hash of the program that r was armed from. ok is false if r is not
// an armed program.
func Original(r io.ReaderAt, size int64) (sum string, ok bool) {
	tail := make([]byte, len(mark)+64)
	if size < int64(len(tail)) {
		return "", false
	}
	if _, err := r.ReadAt(tail, size-int64(len(tail))); err != nil || string(tail[:len(mark)]) != mark {
		return "", false
	}
	return string(tail[len(mark):]), true
}
