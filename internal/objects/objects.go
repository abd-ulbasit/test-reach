// Package objects turns compiled Go packages into named, comparable pieces.
//
// It exists because the rule must know, by name, everything that differs between two builds of
// one program. If a piece were missing or two different pieces looked equal, the rule would not
// see a change and would skip a test that should run. So everything it cannot explain is
// reported as unknown, and nothing is guessed.
//
// It will be replaced by the shared library that the fix-check project builds. Keep the types
// in this file as the only way in.
package objects

import "fmt"

// Hash is a SHA-256.
type Hash [32]byte

// MarshalBinary and UnmarshalBinary keep a saved hash at 32 bytes; gob would write an array
// one number at a time.
func (h Hash) MarshalBinary() ([]byte, error) { return h[:], nil }

// UnmarshalBinary refuses anything that is not a whole hash.
func (h *Hash) UnmarshalBinary(b []byte) error {
	if len(b) != len(h) {
		return fmt.Errorf("a hash of %d bytes", len(b))
	}
	copy(h[:], b)
	return nil
}

// Kind says which rule applies to a symbol.
type Kind uint8

const (
	Func     Kind = iota + 1
	Data          // variables, constants, strings, embedded files
	Type          // type descriptions, method tables
	InitTask      // a package's start-up list
	TestList      // the lists of tests in a generated test main
)

// Symbol is one named piece of a program.
type Symbol struct {
	Key    string // unique in the program: name, ABI, and package for file-local names
	Name   string // as the linker prints it
	Pkg    string
	Kind   Kind
	Code   Hash // bytes, size, flags and every reference by name, the symbol's own name included
	Frame  Hash // functions: stack maps, frame size, pc tables
	Line   Hash // functions: file names and line numbers
	LineNV Hash // the same, module versions removed from file names
	// Refs are the keys of data this symbol points at, and of functions pointed at with an
	// offset that is not zero, because such a function can be entered in the middle.
	Refs []string
	// Calls are the keys of functions this symbol mentions: called, taken as a value, or
	// inlined into it. See Program.Callers.
	Calls []string
	// Str is what reflect prints for a type, empty for anything else.
	Str string
}

// Program is one linked program.
type Program struct {
	Root      string // import path of its main package
	GoVersion string
	Symbols   map[string][]Symbol // by Key; several when copies of one name differ
	InitOrder []string
	GoDebug   string
	Modules   []string          // "path version sum", sorted
	LinkVars  map[string]string // -X values
	// Unexplained lists packages with bytes that no Symbol covers (C code, unknown members),
	// with a hash of those bytes. A change in one means every user of the program runs.
	Unexplained map[string]Hash
	// Unresolved lists kept names and linked functions that no archive defines: the linker
	// makes them up. One that comes or goes is reported.
	Unresolved []string
	// SHA256 is the hash of the program as go build or go test -c makes it, in hex. A recording
	// of any other file is a recording of another program.
	SHA256 string
	// Body is SHA256 with the build ids blanked. Two builds that differ in no more than those
	// have one Body; the rule uses it as a net under the comparison of symbols.
	Body string

	index *index
}
