// Package change is one planted change: the edits to a source tree and to the build.
//
// It exists so that every change is data: it can be stored, shown, applied and undone. If an
// edit were applied or undone wrongly, the benchmark would judge a version nobody described,
// or carry one change into the next and blame the wrong one.
package change

// Change is one difference between the base version and the new one.
type Change struct {
	ID      string
	Project string
	Kind    string // what sort of change, the unit of the report
	Sub     string
	Row     string // for traps: the line of the rule table it aims at
	Where   string
	Desc    string
	Edits   []Edit

	Env     map[string]string // new values of the project's stable variables
	Tags    string            // build tags of the new version
	Ldflags string            // extra linker flags of the new version
	X       string            // new -X version value

	Trap   bool
	Expect []string // traps: exactly the tests that must break
	Gap    string   // a known gap of the design: its wrong skips are listed apart
	Shared bool     // traps: breaks only when tests share servers
	Strict bool     // its effect goes through a file outside the tree: other settings
}

// Op says what an edit does.
type Op string

const (
	Write   Op = "write"   // Path gets content New
	Append  Op = "append"  // New is added at the end
	Replace Op = "replace" // the one place where Old stands gets New
	Sub     Op = "sub"     // Old at byte Off gets New
	Byte    Op = "byte"    // one bit of the byte at Off flips
	Delete  Op = "delete"
	Rename  Op = "rename" // Path moves to To
	Copy    Op = "copy"   // To becomes a copy of Path
	Chmod   Op = "chmod"  // Path gets mode Mode
	Link    Op = "link"   // the symbolic link Path points to To
)

// Edit is one step. Paths are relative to the tree.
type Edit struct {
	Op   Op
	Path string
	To   string `json:",omitempty"`
	Old  string `json:",omitempty"`
	New  string `json:",omitempty"`
	Off  int    `json:",omitempty"`
	Mode uint32 `json:",omitempty"`
}
