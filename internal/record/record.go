// Package record defines what the recorder writes and the rule reads: one file per test.
//
// It exists so that the recorder and the rule agree on one written form. If a field were
// misread here, a test could look as if it had used less than it did, and be skipped wrongly.
// So reading is strict: an unknown version or an unknown field is an error.
package record

import (
	"encoding/json"
	"fmt"
	"io"
)

// Version changes whenever the meaning of a field changes. Old recordings are then refused.
const Version = 3

// Status is how the test ended while it was recorded.
type Status string

const (
	Pass    Status = "pass"
	Fail    Status = "fail"
	Skipped Status = "skip"
	Unknown Status = "unknown"
)

// Edited stands behind the commit of a source tree with changes that are not committed. Two such
// trees are never the same version.
const Edited = "+edited"

// Record is everything seen between two marks.
type Record struct {
	Version int
	Name    string // test name, "" for a set-up part
	Setup   bool   // set-up counts for every test in the same run
	Seq     int    // position in the run, from 0
	Run     string // one run of the recorder
	Status  Status
	Millis  int64

	// Env is what the recorded command began with: the SHA-256 of each variable's value. All
	// later values follow from it and from programs and scripts, which are recorded themselves.
	Env map[string]string

	// Commit and Root say which source tree the tests saw: the commit, with Edited behind it if
	// something was changed, and the folder. Empty means that nobody knows.
	Commit, Root string

	// Ignored are folders that the recorder was told to leave out. Nobody knows what was read there.
	Ignored []string

	Programs map[string]Program // by id used in Proc.Program
	Procs    []Proc

	// Warnings are things the recorder could not follow. A test with a warning is never skipped.
	Warnings []string
}

// Program is a Go program whose functions are recorded.
type Program struct {
	Path   string
	SHA256 string   // of the original file, before traps were written: it tells which version was recorded
	Main   string   // main package path, from the program's build information
	NoTrap []string // functions that could not get a trap: a change in one means every user runs
}

// Proc is one process, or several short ones of the same program merged together
// if they all started and ended inside this record.
type Proc struct {
	ID      int    // stable while the process lives, so later records can point back at its start
	Program string // id in Programs, "" for a program we do not look inside
	Exe     string // path of the file that was started
	ExeSHA  string // for an armed program, the hash of the original file
	Args    []string
	Parent  int  // the process it came from: a fork or a new program goes on with what that one had. 0 is none
	Born    int  // Seq of the record in which it started
	Ended   bool // it ended inside this record
	Merged  int  // how many processes this entry stands for

	Hit   []string // functions entered during this record
	Live  []string // functions found on a stack when this record began
	Lines []string // functions whose file and line were looked up
	Types []string // names of types asked for while running (reflect.typesByString), "*" for all
	Files []File
	Env   []EnvRead
	Conns []Conn
}

// Op says what a process did with a path.
type Op string

const (
	Open     Op = "open"     // opened for reading
	Write    Op = "write"    // opened for writing, created, renamed or removed: not an input by itself
	Stat     Op = "stat"     // asked for type, size or mode
	List     Op = "list"     // read the names in a folder
	Readlink Op = "readlink" // read where a link points
	Exec     Op = "exec"     // started as a program
)

// File is one path a process used.
type File struct {
	Op      Op
	Path    string // absolute, as asked for, relative names already joined
	Real    string // where it led at that moment, all links followed
	Links   []Link // every link passed on the way
	Missing bool   // it was not there
	Made    bool   // a recorded process had created it earlier in this run: not an input
	SHA256  string // content when opened for reading, "" if not read or not a plain file
}

// A File that is an armed program has Real equal to its Program.Path, and the SHA256 of the
// original file.

// Link is one symbolic link on the way to a file.
type Link struct {
	Path, Target string
	Made         bool // a recorded process had made this link earlier in the run
}

// EnvRead is one question about the environment. Name "*" means all of it.
// Value is the SHA-256 of what was found, "" if the variable was not set.
type EnvRead struct{ Name, Value string }

// Conn is an outgoing connection.
type Conn struct {
	Addr     string // host:port or a socket path
	Recorded bool   // a recorded process was listening there
	Nobody   bool   // nobody was: the connection was refused
}

// Read reads one record and refuses anything it does not know.
func Read(r io.Reader) (*Record, error) {
	d := json.NewDecoder(r)
	d.DisallowUnknownFields()
	var rec Record
	if err := d.Decode(&rec); err != nil {
		return nil, fmt.Errorf("read record: %w", err)
	}
	if rec.Version != Version {
		return nil, fmt.Errorf("read record %q: version %d, this program reads version %d", rec.Name, rec.Version, Version)
	}
	return &rec, nil
}

// Write writes one record.
func (rec *Record) Write(w io.Writer) error {
	rec.Version = Version
	e := json.NewEncoder(w)
	e.SetIndent("", " ")
	if err := e.Encode(rec); err != nil {
		return fmt.Errorf("write record %q: %w", rec.Name, err)
	}
	return nil
}
