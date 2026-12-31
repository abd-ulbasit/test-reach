package main

import (
	"encoding/json"
	"errors"
	"flag"
	"os"

	"testreach/internal/snap"
)

func runDiff(args []string) error {
	f := flag.NewFlagSet("diff", flag.ContinueOnError)
	asJSON := f.Bool("json", false, "print everything as JSON")
	limit := f.Int("n", 8, "names shown per line")
	if err := f.Parse(args); err != nil {
		return err
	}
	if f.NArg() != 2 {
		return errors.New("usage: reach diff [-json] OLD NEW")
	}
	old, err := snap.Load(f.Arg(0))
	if err != nil {
		return err
	}
	new, err := snap.Load(f.Arg(1))
	if err != nil {
		return err
	}
	r := snap.Compare(old, new)
	if *asJSON {
		return json.NewEncoder(os.Stdout).Encode(r)
	}
	r.Print(os.Stdout, max(*limit, 0))
	return nil
}
