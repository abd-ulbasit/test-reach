package main

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"testreach/internal/rule"
	"testreach/internal/snap"
)

type planFlags struct {
	old, new, config, tests, without string
	recs                             list
	json, carry, otherBuild          bool
}

// runPlan says which tests the change from one snapshot to another can reach. It ends with an
// error when it has no answer. Then every test must run, and a caller must treat it like that.
func runPlan(args []string) error {
	var f planFlags
	fs := flag.NewFlagSet("plan", flag.ContinueOnError)
	fs.StringVar(&f.old, "old", "", "snapshot of the version that was recorded")
	fs.StringVar(&f.new, "new", "", "snapshot of the changed version")
	fs.Var(&f.recs, "rec", "folder with recordings (may be repeated)")
	fs.StringVar(&f.config, "config", "", "settings file (default: none, two recordings wanted)")
	fs.StringVar(&f.tests, "tests", "", "file with the names of all tests that exist now, one per line")
	fs.BoolVar(&f.json, "json", false, "print the whole plan as JSON")
	fs.BoolVar(&f.carry, "carry", false, "count everything a server did since it started")
	fs.BoolVar(&f.otherBuild, "study", false, "allow recordings of another version; for studies only, not for real decisions")
	fs.StringVar(&f.without, "without", "", "switch one row of the rule off; UNSAFE, for the benchmark only")
	if err := fs.Parse(args); err != nil {
		return err
	}
	p, err := f.plan()
	if err != nil {
		return fmt.Errorf("no answer, run every test: %w", err)
	}
	if f.json {
		e := json.NewEncoder(os.Stdout)
		e.SetIndent("", " ")
		return e.Encode(p)
	}
	return printPlan(os.Stdout, p, rule.Row(f.without))
}

func (f *planFlags) plan() (*rule.Plan, error) {
	in := &rule.Input{Carry: f.carry, OtherBuild: f.otherBuild, Without: rule.Row(f.without), Outside: hashNow}
	var err error
	if in.Config, err = readConfig(f.config); err != nil {
		return nil, err
	}
	if in.Old, err = snap.Load(f.old); err != nil {
		return nil, err
	}
	if in.New, err = snap.Load(f.new); err != nil {
		return nil, err
	}
	if in.Records, err = rule.LoadRecords(f.recs); err != nil {
		return nil, err
	}
	if f.tests != "" {
		if in.Tests, err = readLines(f.tests); err != nil {
			return nil, err
		}
	}
	return rule.Decide(in)
}

func readConfig(path string) (*rule.Config, error) {
	if path == "" {
		return &rule.Config{BuildInputs: []string{}, MinRecordings: 2}, nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open settings: %w", err)
	}
	defer f.Close()
	return rule.ReadConfig(f)
}

func readLines(path string) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open list of tests: %w", err)
	}
	defer f.Close()
	var out []string
	s := bufio.NewScanner(f)
	for s.Scan() {
		if l := strings.TrimSpace(s.Text()); l != "" {
			out = append(out, l)
		}
	}
	return out, s.Err()
}

// hashNow reads a file outside the source tree as it is now. A file that is there but cannot be
// read gets a hash that equals nothing.
func hashNow(path string) (string, bool) {
	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return "", false
	}
	if err != nil {
		return "unreadable now: " + err.Error(), true
	}
	if !info.Mode().IsRegular() {
		return "", true
	}
	f, err := os.Open(path)
	if err != nil {
		return "unreadable now: " + err.Error(), true
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "unreadable now: " + err.Error(), true
	}
	return hex.EncodeToString(h.Sum(nil)), true
}

func printPlan(w io.Writer, p *rule.Plan, without rule.Row) error {
	b := bufio.NewWriter(w)
	if without != "" {
		fmt.Fprintf(b, "UNSAFE: the row %q is switched off\n", without)
	}
	run, all, runMS, allMS := 0, len(p.Tests), int64(0), int64(0)
	for _, t := range p.Tests {
		word := "skip"
		if t.Run {
			word, run, runMS = "run ", run+1, runMS+t.Millis
		}
		allMS += t.Millis
		fmt.Fprintf(b, "%s %s%s\n", word, t.Test, why(t.Reasons))
	}
	for _, e := range p.Everything {
		fmt.Fprintf(b, "every test runs: %s\n", e)
	}
	for _, d := range p.Accounted {
		if d.Tests == 0 {
			fmt.Fprintf(b, "no test reached: %s %s (%s)\n", d.Row, d.What, d.Why)
		}
	}
	fmt.Fprintf(b, "%d of %d tests run, %.1f of %.1f s\n", run, all, float64(runMS)/1000, float64(allMS)/1000)
	return b.Flush()
}

func why(r []rule.Reason) string {
	if len(r) == 0 {
		return ""
	}
	s := fmt.Sprintf("  because of %s %s", r[0].Row, r[0].What)
	if len(r) > 1 {
		s += fmt.Sprintf(" and %d more", len(r)-1)
	}
	return s
}
