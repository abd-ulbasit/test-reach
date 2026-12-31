package main

import (
	"errors"
	"flag"
	"fmt"

	"testreach/internal/trace/arm"
)

// runArm writes the armed copy of a program.
func runArm(args []string) error {
	f := flag.NewFlagSet("arm", flag.ContinueOnError)
	out := f.String("o", "", "where to write the armed copy; its index goes to COPY"+arm.Suffix)
	in, err := oneArg(f, args)
	if err != nil {
		return err
	}
	if in == "" || *out == "" {
		return errors.New("usage: reach arm PROGRAM -o COPY")
	}
	ix, err := arm.Arm(in, *out)
	if err != nil {
		return err
	}
	fmt.Printf("%d functions, %d without a trap\n", len(ix.Funcs), len(ix.NoTrap))
	return nil
}

// oneArg parses flags on either side of one argument.
func oneArg(f *flag.FlagSet, args []string) (string, error) {
	var name string
	for {
		if err := f.Parse(args); err != nil {
			return "", err
		}
		if f.NArg() == 0 {
			return name, nil
		}
		if name != "" {
			return "", fmt.Errorf("one argument too many: %q", f.Arg(0))
		}
		name, args = f.Arg(0), f.Args()[1:]
	}
}
