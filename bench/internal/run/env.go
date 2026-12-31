package run

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"testreach/bench/internal/change"
)

// The environment of a slot is one fixed, small list: the recorder is started with it, every
// server, test and service gets it, and the snapshot is told it. The tool compares what was
// asked for with what the snapshot says, so a value that varies between runs, or one the
// snapshot does not name, would make tests run for no reason. Ports and folders are therefore
// fixed per slot.

func (s *slot) addr(n int) string { return fmt.Sprintf("127.0.0.1:%d", 18100+20*s.index+n) }

// folders are emptied before each test.
func (s *slot) folders() []string {
	return []string{s.path("env", "home"), s.path("env", "tmp"), s.path("env", "work")}
}

// signFile is where the unrecorded service prepares a file for the shop, outside the tree.
func (s *slot) signFile() string { return s.path("env", "sign") }

// env is the list for one version: a planted change of a stable variable changes it.
func (s *slot) env(c change.Change) []string {
	p := s.cfg.Project
	folders := s.folders()
	path := filepath.Join(s.cfg.GoEnv["GOROOT"], "bin") + ":/usr/local/bin:/usr/bin:/bin"
	out := []string{"PATH=" + path, "HOME=" + folders[0], "TMPDIR=" + folders[1]}
	out = append(out, p.Vars(c)...)
	if p.Extra != nil {
		out = append(out, p.Extra(s.runDir(), folders[2], s.addr(0), s.addr(1), s.signFile(), s.cfg.GoEnv)...)
	}
	sort.Strings(out)
	return out
}

func (s *slot) writeEnv(path string, c change.Change) error {
	return os.WriteFile(path, []byte(strings.Join(s.env(c), "\n")+"\n"), 0o644)
}

// runDir is the folder the programs run from, recorded and real alike, so that no path differs.
func (s *slot) runDir() string { return s.path("bin", "run") }
