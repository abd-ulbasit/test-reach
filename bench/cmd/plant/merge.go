package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"testreach/bench/internal/plant"
)

func merge(args []string) error {
	f := flag.NewFlagSet("merge", flag.ContinueOnError)
	list := f.String("list", "", "folder with the committed changes.json")
	out := f.String("out", "", "folder for the report")
	if err := f.Parse(args); err != nil {
		return err
	}
	changes, err := readList(*list)
	if err != nil {
		return err
	}
	own, err := os.ReadFile(filepath.Join(*list, "header.txt"))
	if err != nil {
		return err
	}
	header := own
	var results []plant.Result
	for _, dir := range f.Args() { // oldest first
		// One base.txt for each job, in the folder of its artifact.
		notes, err := filepath.Glob(filepath.Join(dir, "*", "base.txt"))
		if err != nil {
			return err
		}
		for _, note := range notes {
			text, err := os.ReadFile(note)
			if err != nil {
				return err
			}
			header = append(header, text...)
		}
		part, err := readAll(dir)
		if err != nil {
			return err
		}
		results = append(results, part...)
	}
	ids := make([]string, len(changes))
	for i, c := range changes {
		ids[i] = c.ID
	}
	if err := plant.Refuse(string(own), plant.Sabotaged(results)); err != nil {
		return err
	}
	settled := plant.Settle(results)
	s := plant.Sum(ids, settled)
	if err := os.MkdirAll(*out, 0o755); err != nil {
		return err
	}
	text := plant.Text(string(header), s, settled)
	fmt.Print(text)
	if err := writeJSON(filepath.Join(*out, "summary.json"), s); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(*out, "report.txt"), []byte(text), 0o644)
}

// readAll reads every results.jsonl under dir, in the order of the paths.
func readAll(dir string) (out []plant.Result, err error) {
	err = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.Name() != "results.jsonl" {
			return err
		}
		part, err := readResults(path)
		out = append(out, part...)
		return err
	})
	return out, err
}

// readResults reads the lines of one job.
func readResults(path string) (out []plant.Result, err error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	s := bufio.NewScanner(f)
	s.Buffer(nil, 1<<24)
	for s.Scan() {
		var r plant.Result
		if err := json.Unmarshal(s.Bytes(), &r); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		out = append(out, r)
	}
	return out, s.Err()
}
