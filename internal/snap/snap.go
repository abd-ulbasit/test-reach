// Package snap describes one version of a project: its programs, its source tree and the way
// it was built.
//
// It exists so that a comparison never has to look at a working folder that may have moved on.
// If a snapshot left something out, a difference in it would never be noticed.
package snap

import "testreach/internal/objects"

// Snapshot is one version.
type Snapshot struct {
	Version  int
	Commit   string
	Root     string                      // folder the paths in Tree are relative to
	Programs map[string]*objects.Program // by import path of the main package ("x.test" for test binaries)
	// Compiled lists every source file, by path relative to Root, that go build read for each program.
	Compiled map[string][]string
	Tree     map[string]Entry  // every file, link and folder of the source tree, by relative path
	Build    map[string]string // Go version, flags, GOARCH, GOAMD64, GOEXPERIMENT and so on
	Env      map[string]string // environment the tests will get, values hashed
	EnvWhole bool              // Env is all of it: a name that is not there is unset
	Tool     string            // SHA-256 of reach itself and of its settings file
}

// Entry is one path in the source tree.
type Entry struct {
	Type   string // "file", "link", "dir"
	Exec   bool
	Size   int64
	Hash   string   // content of a file
	Target string   // of a link
	Names  []string // sorted names in a folder
}
