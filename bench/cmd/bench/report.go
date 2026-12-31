package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"testreach/bench/internal/report"
	"testreach/bench/internal/run"
)

func writeHeader(dir string, header map[string]string) error {
	data, err := json.MarshalIndent(header, "", " ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "header.json"), data, 0o644)
}

func reportCommand(args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("want one results folder")
	}
	return writeReport(args[0])
}

func readHeader(dir string) (map[string]string, error) {
	header := map[string]string{}
	data, err := os.ReadFile(filepath.Join(dir, "header.json"))
	if err == nil {
		err = json.Unmarshal(data, &header)
	}
	if err != nil {
		return nil, fmt.Errorf("read the header of %s: %w", dir, err)
	}
	return header, nil
}

// writeReport builds report.txt and report.json from the files of a results folder alone.
func writeReport(dir string) error {
	header, err := readHeader(dir)
	if err != nil {
		return err
	}
	files, err := filepath.Glob(filepath.Join(dir, "*.jsonl"))
	if err != nil {
		return err
	}
	var all []run.Result
	for _, f := range files {
		r, err := run.Read(f)
		if err != nil {
			return err
		}
		all = append(all, r...)
	}
	rep := report.Build(header, all)
	if path := header["ledger"]; path != "" {
		sum, err := report.ReadLedger(path)
		if err != nil {
			return err
		}
		rep.Ledger = &sum
	}
	var text strings.Builder
	rep.Text(&text)
	encoded, err := json.MarshalIndent(rep, "", " ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "report.txt"), []byte(text.String()), 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "report.json"), encoded, 0o644); err != nil {
		return err
	}
	// The screen gets the part before the long lists.
	short, _, _ := strings.Cut(text.String(), "\nNot covered by any of this")
	fmt.Printf("%s\nwrong skips: %d changes, through known gaps: %d, hidden failures: %d\nfull report: %s\n",
		short, len(rep.WrongSkips), len(rep.Gaps), len(rep.Hidden), filepath.Join(dir, "report.txt"))
	if bad := rep.Bad(); bad != "" {
		return errors.New(bad)
	}
	return nil
}
