// Command bench plants changes, runs every test for real and counts wrong skips.
//
//	bench run     judge traps and random changes, then write the report
//	bench merge   join the results of the parts of one round
//	bench report  write the report again from a results folder
//	bench flaky   run the unchanged shop many times
//	bench drive   one test run (used under the recorder)
package main

import (
	"encoding/json"
	"fmt"
	"os"

	"testreach/bench/internal/drive"
)

func main() {
	commands := map[string]func([]string) error{
		"run": runCommand, "report": reportCommand, "flaky": flakyCommand, "drive": driveCommand, "merge": mergeCommand,
	}
	if len(os.Args) < 2 || commands[os.Args[1]] == nil {
		fmt.Fprintln(os.Stderr, "usage: bench run|merge|report|flaky|drive ...")
		os.Exit(2)
	}
	if err := commands[os.Args[1]](os.Args[2:]); err != nil {
		fmt.Fprintf(os.Stderr, "bench %s: %v\n", os.Args[1], err)
		os.Exit(1)
	}
}

func driveCommand(args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("want one spec file")
	}
	data, err := os.ReadFile(args[0])
	if err != nil {
		return err
	}
	var spec drive.Spec
	if err := json.Unmarshal(data, &spec); err != nil {
		return fmt.Errorf("read spec %s: %w", args[0], err)
	}
	results, err := drive.Run(spec)
	if err != nil {
		return err
	}
	return drive.Write(spec.Out, results)
}
