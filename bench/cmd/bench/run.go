package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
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
	par, round, random, helm                    int
	seed                                        int64
	teeth                                       bool
	config, ledger, part, changesFrom           string
	partN, parts                                int
	listOnly                                    bool
	versions                                    gen.Versions
	goEnv                                       map[string]string
}

func parse(args []string) (options, error) {
	var o options
	f := flag.NewFlagSet("run", flag.ContinueOnError)
	f.StringVar(&o.mode, "mode", "quick", "quick or full")
	f.StringVar(&o.repo, "repo", ".", "the repository root")
	f.StringVar(&o.work, "work", "/tmp/reach-bench", "trees, programs and recordings")
	f.StringVar(&o.out, "out", "out/bench", "results")
	f.StringVar(&o.tool, "reach", "", "the reach program")
	f.StringVar(&o.only, "only", "", "judge only changes whose id holds one of these texts, separated by commas")
	f.StringVar(&o.projects, "projects", "", "shop, helm or both; default by mode")
	f.IntVar(&o.par, "par", 1, "changes judged at once")
	f.IntVar(&o.round, "round", 1, "round number, part of the seed")
	f.IntVar(&o.random, "random", -1, "random changes for shop; default by mode")
	f.IntVar(&o.helm, "helm", -1, "random changes for Helm; default by mode")
	f.Int64Var(&o.seed, "seed", 0, "repeat an earlier seed")
	f.StringVar(&o.config, "config", "", "settings file of the rule; default bench/projects/NAME.settings.json")
	f.StringVar(&o.part, "part", "1/1", "judge one share of the changes, as 2/6")
	f.BoolVar(&o.listOnly, "list-only", false, "write the list of changes and stop, for the parts to share")
	f.StringVar(&o.changesFrom, "changes", "", "folder of a -list-only run: judge its list")
	f.BoolVar(&o.teeth, "teeth", true, "also ask with each line of the rule switched off")
	if err := f.Parse(args); err != nil {
		return o, err
	}
	o.defaults()
	if _, err := fmt.Sscanf(o.part, "%d/%d", &o.partN, &o.parts); err != nil || o.partN < 1 || o.partN > o.parts {
		return o, fmt.Errorf("-part %q is not like 2/6", o.part)
	}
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
	// The project is built without workspaces, so the tool must describe it without them too. Otherwise
	// a change that adds a file named go.work can be built and not be described.
	os.Setenv("GOWORK", "off")
	if o.goEnv, err = project.GoEnv(); err != nil {
		return err
	}
	os.Setenv("CGO_ENABLED", "0") // the tool must build what the benchmark builds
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
	switch {
	case o.listOnly:
		out += "-list"
	case o.parts > 1:
		out += fmt.Sprintf("-part%dof%d", o.partN, o.parts)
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
	if err := o.takeChanges(out, header); err != nil {
		return err
	}
	for _, name := range strings.Split(o.projects, ",") {
		if err := o.project(name, out); err != nil {
			return err
		}
	}
	if o.listOnly {
		fmt.Println("list of changes written to", out)
		return nil
	}
	return writeReport(out)
}

// takeChanges copies the list of a -list-only run, after checking that it was made by the same
// versions from the same seed.
func (o options) takeChanges(out string, header map[string]string) error {
	if o.changesFrom == "" {
		return nil
	}
	other, err := readHeader(o.changesFrom)
	if err != nil {
		return err
	}
	for _, key := range []string{"seed number", "tool", "benchmark", "mode", "arch", "projects"} {
		if other[key] != header[key] {
			return fmt.Errorf("-changes %s: its %s is %q, this run's is %q", o.changesFrom, key, other[key], header[key])
		}
	}
	for _, name := range strings.Split(o.projects, ",") {
		data, err := os.ReadFile(filepath.Join(o.changesFrom, name+"-changes.json"))
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(out, name+"-changes.json"), data, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// settings are the rule's settings files that exist, for the projects of this run.
func (o options) settings() []string {
	var out []string
	for _, name := range strings.Split(o.projects, ",") {
		for _, path := range []string{o.settingsOf(name), o.existing(name + ".strict.settings.json")} {
			if path != "" {
				out = append(out, path)
			}
		}
	}
	return out
}

func (o options) settingsOf(name string) string {
	if o.config != "" {
		return o.config
	}
	return o.existing(name + ".settings.json")
}

// existing is the path of a file under bench/projects, "" if it is not there.
func (o options) existing(file string) string {
	path := filepath.Join(o.repo, "bench", "projects", file)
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
	ledger, err := filepath.Rel(o.repo, o.ledger)
	if err != nil {
		return nil, err
	}
	header := map[string]string{"seed": fmt.Sprintf("%d (%s)", o.seed, how), "tool": v.Tool,
		"seed number": fmt.Sprint(o.seed), "arch": runtime.GOARCH, "projects": o.projects, "part": o.part,
		"only": o.only, "benchmark": v.Bench, "mode": o.mode, "ledger": ledger,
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
	key := report.Key{Seed: fmt.Sprint(o.seed), Tool: o.versions.Tool, Bench: o.versions.Bench}
	cfg := run.Config{Project: p, Tool: reach.Tool{Path: o.tool, Config: o.settingsOf(name)}, Work: o.work,
		Out: out, Par: o.par, Seed: o.seed, GoEnv: o.goEnv, Part: o.partN, Parts: o.parts, ListOnly: o.listOnly,
		Judged: func(r run.Result) {
			if err := report.Add(o.ledger, key, time.Now().UTC().Format(time.DateOnly), r); err != nil {
				fmt.Fprintln(os.Stderr, "LEDGER NOT WRITTEN:", err)
				os.Exit(1)
			}
		},
		Strict: o.existing(name + ".strict.settings.json"), Fake: os.Getenv("REACH_FAKE") != "",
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

func (o options) wanted(id string) bool {
	return slices.ContainsFunc(strings.Split(o.only, ","), func(text string) bool { return strings.Contains(id, text) })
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
		if o.wanted(c.ID) {
			chosen = append(chosen, c)
		}
	}
	return chosen, nil
}
