// Package rule decides, for every recorded test, whether a change can reach it.
//
// It exists to give one answer that can be trusted: skip only when every difference between two
// versions is accounted for. If it were wrong in the direction of "skip", a broken change would
// pass unseen, so every doubt ends in "run".
package rule

// Plan is the answer for one change.
type Plan struct {
	Old, New string // commits
	// Everything is set when some difference makes every test run, with the reasons.
	Everything []string
	Tests      []Decision // sorted by name
	// Accounted says for every difference how it was dealt with, so a person can check it.
	Accounted []Difference
}

// Decision is the answer for one test.
type Decision struct {
	Test    string
	Run     bool
	Reasons []Reason // empty for a skip
	Millis  int64    // mean time while recorded
}

// Row names a line of the table "The rule" in docs/DESIGN.md.
type Row string

const (
	RowFunc       Row = "function"
	RowData       Row = "data"
	RowInit       Row = "start-up"
	RowLine       Row = "line"
	RowBuildInfo  Row = "build-info"
	RowFile       Row = "file"
	RowFolder     Row = "folder"
	RowLink       Row = "link"
	RowEnv        Row = "environment"
	RowBuild      Row = "build"
	RowUnread     Row = "unread-file"
	RowUnknown    Row = "unknown"
	RowNew        Row = "new-test"
	RowLastResult Row = "last-result"
	RowServer     Row = "outside-server"
	RowWarning    Row = "warning"
	RowShared     Row = "shared-server"
)

// Reason says why a test runs.
type Reason struct {
	Row  Row
	What string // the function, variable, file, ... that made the difference
}

// Difference is one thing that differs between the versions.
type Difference struct {
	Row   Row
	What  string
	Tests int    // how many tests it makes run
	Why   string // for a difference that reaches no test: why that is safe
}
