package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"testreach/bench/internal/project"
	"testreach/bench/internal/run"
)

// flakyCommand runs the unchanged shop again and again: a benchmark over tests that fail by
// chance would blame changes for them.
func flakyCommand(args []string) error {
	f := flag.NewFlagSet("flaky", flag.ContinueOnError)
	repo := f.String("repo", ".", "the repository root")
	work := f.String("work", "bench/out/flaky", "scratch folder")
	rounds := f.Int("rounds", 30, "full runs")
	if err := f.Parse(args); err != nil {
		return err
	}
	root, err := filepath.Abs(*repo)
	if err != nil {
		return err
	}
	dir, err := filepath.Abs(*work)
	if err != nil {
		return err
	}
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	shop := project.Shop(filepath.Join(root, "bench", "projects", "shop"))
	bad, tests, err := run.Flaky(shop, dir, *rounds, func(format string, args ...any) { fmt.Printf(format+"\n", args...) })
	if err != nil {
		return err
	}
	if len(bad) > 0 {
		return fmt.Errorf("%d failures over %d rounds: %v", len(bad), *rounds, bad)
	}
	fmt.Printf("%d rounds of %d tests: all passed every time\n", *rounds, tests)
	return nil
}
