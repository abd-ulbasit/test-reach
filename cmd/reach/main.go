// Command reach records what end-to-end tests make real servers run, and says which tests a
// change can reach. See docs/DESIGN.md.
package main

import (
	"fmt"
	"os"
)

// command is one subcommand. Each lives in its own file and is listed here.
type command struct {
	name, use string
	run       func(args []string) error
}

func commands() []command {
	return []command{
		{"snap", "describe one version of a project", runSnap},
		{"diff", "list what differs between two snapshots", runDiff},
		{"arm", "write a copy of a program with a trap at every function", runArm},
		{"record", "run a command and record what every process uses", runRecord},
		{"mark", "end the current record, from inside a recorded command", runMark},
		{"plan", "say which recorded tests a change can reach", runPlan},
	}
}

func main() {
	if len(os.Args) > 1 {
		for _, c := range commands() {
			if c.name != os.Args[1] {
				continue
			}
			if err := c.run(os.Args[2:]); err != nil {
				fmt.Fprintf(os.Stderr, "reach %s: %v\n", c.name, err)
				os.Exit(1)
			}
			return
		}
	}
	fmt.Fprintln(os.Stderr, "usage: reach COMMAND ...")
	for _, c := range commands() {
		fmt.Fprintf(os.Stderr, "  %-8s %s\n", c.name, c.use)
	}
	os.Exit(2)
}
