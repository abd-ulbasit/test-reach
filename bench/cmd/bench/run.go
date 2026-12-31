package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"testreach/bench/internal/change"
	"testreach/bench/internal/gen"
	"testreach/bench/internal/project"
	"testreach/bench/internal/reach"
	"testreach/bench/internal/report"
	"testreach/bench/internal/run"
	"testreach/bench/internal/traps"
)

type options struct {
	mode, repo, work, out, tool, only, projects string
	par, jobs, round, random, helm              int
	seed                                        int64
	teeth                                       bool
	config, ledger                              string
	versions                                    gen.Versions
	goEnv                                       map[string]string
}

func parse(args []string) (options, error) {
	var o options
	f := flag.NewFlagSet("run", flag.ContinueOnError)
	f.StringVar(&o.mode, "mode", "quick", "quick or full")
	f.StringVar(&o.repo, "repo", ".", "the repository root")
	f.StringVar(&o.work, "work", "bench/out/work", "trees, programs and recordings")
	f.StringVar(&o.out, "out", "bench/out", "results")
	f.StringVar(&o.tool, "reach", "", "the reach program")
	f.StringVar(&o.only, "only", "", "judge only changes whose id holds this text")
	f.StringVar(&o.projects, "projects", "", "shop, helm or both; default by mode")
	f.IntVar(&o.par, "par", 1, "changes judged at once")
	f.IntVar(&o.jobs, "jobs", 3, "tests at once, where tests share no server")
	f.IntVar(&o.round, "round", 1, "round number, part of the seed")
	f.IntVar(&o.random, "random", -1, "random changes for shop; default by mode")
	f.IntVar(&o.helm, "helm", -1, "random changes for Helm; default by mode")
	f.Int64Var(&o.seed, "seed", 0, "repeat an earlier seed")
	f.StringVar(&o.config, "config", "", "settings file of the rule; default bench/projects/NAME.settings if there is one")
	f.BoolVar(&o.teeth, "teeth", true, "also ask with each line of the rule switched off")
	if err := f.Parse(args); err != nil {
		return o, err
	}
	o.defaults()
	if o.tool == "" {
		return o, fmt.Errorf("-reach is needed")
	}
	return o, nil
}

func (o *options) defaults() {
	sizes := map[string][3]any{"quick": {"shop", 40, 0}, "full": {"shop,helm", 300, 300}}
	size, ok := sizes[o.mode]
	if !ok {
		size = sizes["quick"]
	}
	if o.projects == "" {
		o.projects = size[0].(string)
	}
	if o.random < 0 {
		o.random = size[1].(int)
	}
	if o.helm < 0 {
		o.helm = size[2].(int)
	}
}

func runCommand(args []string) error {
	o, err := parse(args)
	if err != nil {
		return err
	}
	// The same stamps in every build, also those the tool makes: the commit and the state of
	// the repository must not differ between the two versions of a change.
	os.Setenv("GOFLAGS", "-buildvcs=false")
	if o.goEnv, err = project.GoEnv(); err != nil {
		return err
	}
	for _, p := range []*string{&o.repo, &o.work, &o.out, &o.tool} {
		if *p, err = filepath.Abs(*p); err != nil {
			return err
		}
	}
	o.ledger = filepath.Join(o.repo, "bench", "ledger.jsonl")
	if os.Getenv("REACH_FAKE") != "" {
		o.ledger = filepath.Join(o.out, "ledger-fake.jsonl") // a stand-in must not count
	}
	header, err := o.header()
	if err != nil {
		return err
	}
	out := filepath.Join(o.out, fmt.Sprintf("%s-%s-%s-%d", o.mode, o.versions.Tool, o.versions.Bench, o.seed))
	if mode := os.Getenv("REACH_FAKE"); mode != "" {
		out += "-fake-" + mode
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	for k, v := range header {
		fmt.Printf("%s: %s\n", k, v)
	}
	if err := writeHeader(out, header); err != nil {
		return err
	}
	for _, name := range strings.Split(o.projects, ",") {
		if err := o.project(name, out); err != nil {
			return err
		}
	}
	return writeReport(out)
}

// settings are the rule's settings files that exist, for the projects of this run.
func (o options) settings() []string {
	var out []string
	for _, name := range strings.Split(o.projects, ",") {
		if path := o.settingsOf(name); path != "" {
			out = append(out, path)
		}
	}
	return out
}

func (o options) settingsOf(name string) string {
	if o.config != "" {
		return o.config
	}
	path := filepath.Join(o.repo, "bench", "projects", name+".settings")
	if _, err := os.Stat(path); err != nil {
		return ""
	}
	return path
}

// header fixes the seed and says what was judged.
func (o *options) header() (map[string]string, error) {
	v, err := gen.Seed(o.repo, o.round, o.settings())
	if err != nil {
		return nil, err
	}
	how := fmt.Sprintf("from %d Go files of the tool, the benchmark and the settings, round %d", v.Files, o.round)
	if o.seed == 0 {
		o.seed = v.Seed
	} else {
		how = "given with -seed"
	}
	o.versions = v
	header := map[string]string{"seed": fmt.Sprintf("%d (%s)", o.seed, how), "tool": v.Tool,
		"benchmark": v.Bench, "mode": o.mode, "ledger": o.ledger,
		"started": time.Now().UTC().Format(time.RFC3339)}
	if mode := os.Getenv("REACH_FAKE"); mode != "" {
		header["FAKE TOOL"] = "these numbers judge a stand-in (" + mode + "), not reach"
	}
	return header, nil
}

func (o options) project(name, out string) error {
	var p *project.Project
	randomCount := o.random
	switch name {
	case "shop":
		p = project.Shop(filepath.Join(o.repo, "bench", "projects", "shop"))
	case "helm":
		source, err := project.PrepareHelm(filepath.Join(o.work, "helm-source"))
		if err != nil {
			return err
		}
		p, randomCount = project.Helm(source), o.helm
	default:
		return fmt.Errorf("unknown project %q", name)
	}
	entry := report.Entry{Date: time.Now().UTC().Format(time.DateOnly), Seed: fmt.Sprint(o.seed),
		Tool: o.versions.Tool, Bench: o.versions.Bench}
	cfg := run.Config{Project: p, Tool: reach.Tool{Path: o.tool, Config: o.settingsOf(name)}, Work: o.work,
		Out: out, Par: o.par, Seed: o.seed, GoEnv: o.goEnv,
		Judged: func(r run.Result) {
			if err := report.Append(o.ledger, entry, r); err != nil {
				fmt.Fprintln(os.Stderr, "LEDGER NOT WRITTEN:", err)
				os.Exit(1)
			}
		},
		Jobs: o.jobs, Fake: os.Getenv("REACH_FAKE") != "",
		Log: func(format string, args ...any) { fmt.Printf(format+"\n", args...) }}
	if o.teeth {
		cfg.Rows = reach.Rows
	}
	var err error
	if cfg.Self, err = os.Executable(); err != nil {
		return err
	}
	return run.Run(cfg, func(tree string, usage reach.Usage) ([]change.Change, error) {
		return o.changes(p, tree, usage, randomCount)
	})
}

// changes are the traps, then the random ones.
func (o options) changes(p *project.Project, tree string, usage reach.Usage, n int) ([]change.Change, error) {
	var list []change.Change
	if p.Name == "shop" {
		list = traps.Shop()
	}
	random, usedUp, err := gen.Generate(gen.Config{Project: p.Name, Tree: tree, Patterns: p.Patterns,
		Usage: usage, OtherEnv: p.OtherEnv, TestEnv: p.TestEnv, LinkDirs: p.LinkDirs, Seed: o.seed}, n)
	if err != nil {
		return nil, err
	}
	if len(usedUp) > 0 {
		fmt.Printf("%s: nothing new left to change for: %s\n", p.Name, strings.Join(usedUp, ", "))
	}
	fmt.Printf("%s: %d traps, %d random changes, aimed with %d recorded functions and %d files\n",
		p.Name, len(list), len(random), len(usage.Funcs), len(usage.Files))
	var chosen []change.Change
	for _, c := range append(list, random...) {
		if strings.Contains(c.ID, o.only) {
			chosen = append(chosen, c)
		}
	}
	return chosen, nil
}
