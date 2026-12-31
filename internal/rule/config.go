package rule

import (
	"encoding/json"
	"fmt"
	"io"
	"path"
	"strings"
)

// Config holds what only the user can know. Every entry makes the rule skip more, so each one
// needs a reason, and the reasons are printed with the plan.
type Config struct {
	// BuildInputs are paths the build itself depends on, apart from what the compiler reads.
	// A change in one makes every test run. It must be present, even if empty: an answer is wanted.
	BuildInputs []string
	// Harmless are paths that cannot matter although we have not seen every reader. A changed
	// file that nothing compiled, nobody recorded read and nobody calls harmless runs everything.
	Harmless []Claim
	// Servers are outside servers whose version is part of Snapshot.Build under Key.
	Servers []Server
	// Outside says why files outside the source tree are the same for both versions, for example
	// because both ran in one container image. Without it such files are compared by content.
	Outside string
	// Ignore are reasons to run that the user takes the responsibility for dropping.
	Ignore []Exception
	// Isolated says why no test sees what another one leaves behind, for example because each
	// starts its own servers, in real use as well as while recording. Without it all tests are
	// one unit: if one runs, all run.
	Isolated string
	// MinRecordings is how often a test must have been recorded before it may be skipped.
	MinRecordings int
}

// Claim is a path pattern with a reason. "docs/**" covers everything below docs.
type Claim struct{ Path, Why string }

// Server is an outside server that a test may talk to. Files are the paths of the source tree it
// reads by itself, unseen by the recorder. A change in one makes every test run.
type Server struct {
	Addr, Key, Why string
	Files          []string
}

// Exception drops reasons of one row whose What matches the pattern.
type Exception struct {
	Row       Row
	What, Why string
}

// ReadConfig reads the settings and refuses an incomplete or unknown entry.
func ReadConfig(r io.Reader) (*Config, error) {
	d := json.NewDecoder(r)
	d.DisallowUnknownFields()
	var c Config
	if err := d.Decode(&c); err != nil {
		return nil, fmt.Errorf("read settings: %w", err)
	}
	return &c, c.check()
}

func (c *Config) check() error {
	if c.BuildInputs == nil {
		return fmt.Errorf("settings: BuildInputs is missing; write [] if the build needs nothing but the compiler's own files")
	}
	if c.MinRecordings < 1 {
		return fmt.Errorf("settings: MinRecordings is %d, it must be at least 1", c.MinRecordings)
	}
	for _, b := range c.BuildInputs {
		if err := validPattern(b); err != nil {
			return err
		}
	}
	for _, s := range c.Servers {
		if s.Files == nil {
			return fmt.Errorf("settings: server %q: Files is missing; write [] if it reads nothing from the source tree", s.Addr)
		}
		for _, f := range s.Files {
			if err := validPattern(f); err != nil {
				return err
			}
		}
	}
	for _, h := range c.Harmless {
		if h.Path == "" || h.Why == "" {
			return fmt.Errorf("settings: Harmless entry %q needs a path and a reason", h.Path)
		}
	}
	for _, s := range c.Servers {
		if s.Addr == "" || s.Key == "" || s.Why == "" {
			return fmt.Errorf("settings: server %q needs an address, a key and a reason", s.Addr)
		}
	}
	for _, e := range c.Ignore {
		if e.Row == "" || e.What == "" || e.Why == "" {
			return fmt.Errorf("settings: exception %q needs a row, a pattern and a reason", e.What)
		}
	}
	return nil
}

// match tells whether a pattern covers a path. "x/**" covers x and all below it, "**/*.md" covers
// every file of that name in any folder; a star alone does not cross a slash. A broken pattern matches nothing, which is the safe side for every caller except
// BuildInputs, where validPattern has refused it before.
func match(pattern, name string) bool {
	if below, ok := strings.CutSuffix(pattern, "/**"); ok {
		return name == below || strings.HasPrefix(name, below+"/")
	}
	if last, ok := strings.CutPrefix(pattern, "**/"); ok {
		pattern, name = last, path.Base(name)
	}
	ok, err := path.Match(pattern, name)
	return err == nil && ok
}

func validPattern(p string) error {
	if _, err := path.Match(strings.TrimPrefix(strings.TrimSuffix(p, "/**"), "**/"), "x"); err != nil {
		return fmt.Errorf("settings: pattern %q: %w", p, err)
	}
	return nil
}
