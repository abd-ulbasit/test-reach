package run

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"testreach/bench/internal/change"
	"testreach/bench/internal/drive"
	"testreach/bench/internal/reach"
)

// Shared is how a change went when all tests use the same running servers, as in many CI
// systems. There one test can break because of what another one left behind.
type Shared struct {
	Failed            []string `json:",omitempty"` // failed both times
	Unconfirmed       []string `json:",omitempty"` // failed once
	NoAnswer          string   `json:",omitempty"` // "reach plan" gave an error, so all tests are selected
	Selected          int
	Missed            []string          `json:",omitempty"` // failed and not selected: wrong skips
	MissedUnconfirmed []string          `json:",omitempty"`
	Outputs           map[string]string `json:",omitempty"`
}

// rowShared is the line of the rule that only matters here.
const rowShared = "shared-server"

func (s *slot) hasServers(bin string) bool {
	return len(s.cfg.Project.Servers(s.tree, bin, s.addr(0))) > 0
}

// shared judges the change once more, with servers that all tests share and with settings that do
// not call the tests isolated.
func (s *slot) shared(raw, bin string, tests []drive.Test, c change.Change, r *Result, ask asker) error {
	if !s.hasServers(bin) {
		return nil
	}
	tool, err := s.notIsolated(s.cfg.toolFor(c))
	if err != nil {
		return err
	}
	r.Shared = &Shared{}
	selected, plan, _, err := ask(tool, "")
	if errors.As(err, &reach.NoAnswer{}) {
		r.Shared.NoAnswer, plan = err.Error(), []byte(err.Error())
	} else if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(raw, "plan-shared.json"), plan, 0o644); err != nil {
		return err
	}
	failed, once, output, err := s.twice(raw, "shared", bin, tests, c, false)
	if err != nil {
		return err
	}
	r.Shared.Failed, r.Shared.Unconfirmed, r.Shared.Outputs = failed, once, output
	r.Shared.Selected, r.Shared.Missed, r.Shared.MissedUnconfirmed = len(selected), missing(failed, selected), missing(once, selected)
	if len(failed) == 0 {
		return nil
	}
	without, _, _, err := ask(tool, rowShared)
	if err != nil && !errors.As(err, &reach.NoAnswer{}) {
		return err
	}
	if m := missing(failed, without); len(m) > 0 {
		if r.Without == nil {
			r.Without = map[string][]string{}
		}
		r.Without[rowShared] = m
	}
	return nil
}

// notIsolated writes the settings again without the word that each test has servers of its own.
func (s *slot) notIsolated(tool reach.Tool) (reach.Tool, error) {
	if tool.Config == "" {
		return tool, nil
	}
	data, err := os.ReadFile(tool.Config)
	if err != nil {
		return tool, err
	}
	var settings map[string]json.RawMessage
	if err := json.Unmarshal(data, &settings); err != nil {
		return tool, fmt.Errorf("read settings %s: %w", tool.Config, err)
	}
	delete(settings, "Isolated")
	tool.Config = s.path("shared.settings.json")
	return tool, writeJSON(tool.Config, settings)
}
