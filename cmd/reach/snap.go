package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"testreach/internal/snap"
)

type repeated []string

func (r *repeated) String() string     { return strings.Join(*r, " ") }
func (r *repeated) Set(v string) error { *r = append(*r, v); return nil }

func runSnap(args []string) error {
	var o snap.Options
	f := flag.NewFlagSet("snap", flag.ContinueOnError)
	out := f.String("o", "", "file to write")
	f.StringVar(&o.Dir, "C", ".", "source folder")
	f.Var((*repeated)(&o.Packages), "pkg", "main package (repeatable)")
	f.Var((*repeated)(&o.Tests), "test", "package whose test binary is a program (repeatable)")
	f.StringVar(&o.LdFlags, "ldflags", "", "as for go build")
	f.StringVar(&o.Tags, "tags", "", "as for go build")
	f.Var((*repeated)(&o.Flags), "buildflag", "further go build flag (repeatable)")
	f.Var((*repeated)(&o.Env), "env", "NAME=value the tests will get (repeatable)")
	f.StringVar(&o.EnvFile, "envfile", "", "file with the whole environment that the tests start with, one NAME=value per line; without it, a test that reads another variable than those given with -env runs")
	f.Var((*repeated)(&o.Facts), "fact", "NAME=value about the test machine, for example the cluster version; another value makes every test run (repeatable)")
	f.StringVar(&o.Settings, "settings", "", "settings file of reach")
	cache, err := os.UserCacheDir()
	if err == nil {
		cache = filepath.Join(cache, "reach", "objects")
	}
	f.StringVar(&o.CacheDir, "cache", cache, "where package tables are cached; empty for none")
	if err := f.Parse(args); err != nil {
		return err
	}
	if *out == "" || f.NArg() > 0 {
		return errors.New("usage: reach snap -o FILE [-C DIR] -pkg ./cmd [-test ./test/e2e]")
	}
	s, err := snap.Take(o)
	if err != nil {
		return err
	}
	if err := s.Save(*out); err != nil {
		return err
	}
	for name, p := range s.Programs {
		fmt.Printf("%s: %d symbols, %d packages with unexplained bytes\n", name, len(p.Symbols), len(p.Unexplained))
	}
	return nil
}
