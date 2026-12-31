package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"testreach/bench/internal/merge"
	"testreach/bench/internal/report"
	"testreach/bench/internal/run"
)

// mergeCommand joins the parts of one round. What every part judged goes into the ledger first,
// also when the merge then fails: a round that was cut short still happened.
func mergeCommand(args []string) error {
	f := flag.NewFlagSet("merge", flag.ContinueOnError)
	repo := f.String("repo", ".", "the repository root, for the ledger")
	out := f.String("out", "out/bench/merged", "folder for the joined results")
	if err := f.Parse(args); err != nil {
		return err
	}
	var parts []merge.Part
	var errs []error
	for _, dir := range f.Args() {
		p, err := merge.Read(dir)
		errs = append(errs, err, addToLedger(*repo, p))
		parts = append(parts, p)
	}
	if err := errors.Join(errs...); err != nil {
		return err
	}
	all, err := merge.Check(parts)
	if err != nil {
		return fmt.Errorf("NOT MERGED: %w", err)
	}
	header := parts[0].Header
	header["part"] = fmt.Sprintf("all %d merged", len(parts))
	ledger, err := filepath.Abs(filepath.Join(*repo, header["ledger"]))
	if err != nil {
		return err
	}
	header["ledger"] = ledger
	return writeMerged(*out, header, all)
}

func addToLedger(repo string, p merge.Part) error {
	// Without a header nothing is known about the run; with the stand-in it is not evidence.
	if p.Header == nil || p.Header["FAKE TOOL"] != "" {
		return nil
	}
	key := report.Key{Seed: p.Header["seed number"], Tool: p.Header["tool"], Bench: p.Header["benchmark"]}
	var all []run.Result
	for _, results := range p.Results {
		all = append(all, results...)
	}
	return report.Add(filepath.Join(repo, "bench", "ledger.jsonl"), key, time.Now().UTC().Format(time.DateOnly), all...)
}

func writeMerged(dir string, header map[string]string, all map[string][]run.Result) error {
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if header["FAKE TOOL"] != "" {
		header["ledger"] = "" // the stand-in's runs are not in any ledger that counts
	}
	if err := writeHeader(dir, header); err != nil {
		return err
	}
	for project, results := range all {
		var b strings.Builder
		for _, r := range results {
			line, err := json.Marshal(r)
			if err != nil {
				return err
			}
			b.Write(append(line, '\n'))
		}
		if err := os.WriteFile(filepath.Join(dir, project+".jsonl"), []byte(b.String()), 0o644); err != nil {
			return err
		}
	}
	return writeReport(dir)
}
