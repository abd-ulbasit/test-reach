package run

import (
	"fmt"

	"testreach/bench/internal/change"
	"testreach/bench/internal/project"
)

// Flaky runs the unchanged project many times and returns every failure.
func Flaky(p *project.Project, work string, rounds int, log func(string, ...any)) (bad []string, tests int, err error) {
	goEnv, err := project.GoEnv()
	if err != nil {
		return nil, 0, err
	}
	s := newSlot(Config{Project: p, Work: work, GoEnv: goEnv}, 0)
	if err := s.prepare(); err != nil {
		return nil, 0, err
	}
	bin, list, none := s.path("bin", "plain"), s.baseTests, change.Change{}
	for i := range rounds {
		results, err := s.execute(s.path("round"), bin, list, none, i%2 == 0)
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
