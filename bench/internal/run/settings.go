package run

import (
	"bytes"
	"fmt"
	"os"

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

// strictHere writes the strict settings for this slot. They excuse a few folders that the driver of
// the benchmark empties before each test, and SLOT stands for the folder of the slot there: without
// that every test runs for them alone, and no trap with these settings can fail.
func (s *slot) strictHere() error {
	if s.cfg.Strict == "" {
		return nil
	}
	data, err := os.ReadFile(s.cfg.Strict)
	if err != nil {
		return fmt.Errorf("read the strict settings: %w", err)
	}
	s.cfg.Strict = s.path("strict.settings.json")
	return os.WriteFile(s.cfg.Strict, bytes.ReplaceAll(data, []byte("SLOT"), []byte(s.dir)), 0o644)
}

// settingsKinds are the base snapshots to make: one per settings file.
func (c Config) settingsKinds() []bool {
	if c.Strict == "" {
		return []bool{false}
	}
	return []bool{false, true}
}
