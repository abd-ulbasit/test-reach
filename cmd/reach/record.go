package main

import (
	"errors"
	"flag"
	"os"
	"strings"

	"testreach/internal/trace"
)

// list is a flag that may be given several times.
type list []string

func (l *list) String() string     { return strings.Join(*l, " ") }
func (l *list) Set(v string) error { *l = append(*l, v); return nil }

// runRecord runs a command under the recorder. It exits with the command's code.
func runRecord(args []string) error {
	f := flag.NewFlagSet("record", flag.ContinueOnError)
	var o trace.Options
	var ignore, indexes list
	f.StringVar(&o.Dir, "o", "", "folder for the records")
	f.StringVar(&o.Name, "name", "all", "name of the record if the command never marks")
	f.StringVar(&o.Source, "C", "", "folder of the source tree that the tests see; without it no recording can be used for a decision")
	f.Var(&ignore, "ignore", "path prefix that is not an input (may be repeated)")
	f.Var(&indexes, "index", "index file or folder of them, besides PROGRAM.reach (may be repeated)")
	if err := f.Parse(args); err != nil {
		return err
	}
	o.Ignore, o.Indexes, o.Argv = ignore, indexes, f.Args()
	if o.Dir == "" || len(o.Argv) == 0 {
		return errors.New("usage: reach record -o DIR -C SOURCE [-ignore PREFIX]... -- CMD ARGS")
	}
	code, err := trace.Record(o)
	if err == nil && code != 0 {
		os.Exit(code)
	}
	return err
}
