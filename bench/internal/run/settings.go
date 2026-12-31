package run

import (
	"testreach/bench/internal/change"
	"testreach/bench/internal/reach"
)

// The main settings tell the tool that nothing outside the source tree changes between the two
// versions. A planted change whose effect goes through a file outside the tree would make that
// untrue, so it is judged with the strict settings, which do not say it.

func (c Config) toolFor(ch change.Change) reach.Tool {
	t := c.Tool
	if ch.Strict {
		t.Config = c.Strict
	}
	return t
}

// settingsKinds are the base snapshots to make: one per settings file.
func (c Config) settingsKinds() []bool {
	if c.Strict == "" {
		return []bool{false}
	}
	return []bool{false, true}
}
