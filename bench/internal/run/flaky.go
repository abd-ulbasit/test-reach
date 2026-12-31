package run

import (
	"fmt"
	"path/filepath"

	"testreach/bench/internal/change"
	"testreach/bench/internal/project"
)

// Flaky runs the unchanged project many times and returns every failure.
func Flaky(p *project.Project, work string, rounds int, log func(string, ...any)) (bad []string, tests int, err error) {
	goEnv, err := project.GoEnv()
	if err != nil {
		return nil, 0, err
	}
	s := newSlot(Config{Project: p, Work: work, Jobs: 1, GoEnv: goEnv}, 0)
	if err := change.CopyTree(p.Source, s.tree); err != nil {
		return nil, 0, err
	}
	bin := s.path("bin")
	none := change.Change{}
	if err := p.Build(s.tree, bin, none); err != nil {
		return nil, 0, err
	}
	list, err := p.List(s.tree, bin)
	if err != nil {
		return nil, 0, err
	}
	for i := range rounds {
		results, err := s.execute(filepath.Join(s.dir, "round"), bin, list, none)
		if err != nil {
			return nil, 0, err
		}
		failed := failures(results)
		log("round %d: %d of %d failed %v", i+1, len(failed), len(list), failed)
		for _, f := range failed {
			bad = append(bad, fmt.Sprintf("round %d %s: %s", i+1, f, outputs(results)[f]))
		}
	}
	return bad, len(list), nil
}
