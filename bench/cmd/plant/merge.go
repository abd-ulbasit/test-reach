package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"testreach/bench/internal/plant"
)

func merge(args []string) error {
	f := flag.NewFlagSet("merge", flag.ContinueOnError)
	list := f.String("list", "", "folder that plant list wrote")
	out := f.String("out", "", "folder for the report")
	if err := f.Parse(args); err != nil {
		return err
	}
	changes, err := readList(*list)
	if err != nil {
		return err
	}
	header, err := os.ReadFile(filepath.Join(*list, "header.txt"))
	if err != nil {
		return err
	}
	var results []plant.Result
	for _, dir := range f.Args() {
		base, err := os.ReadFile(filepath.Join(dir, "base.txt"))
		if errors.Is(err, fs.ErrNotExist) {
			base = []byte("this part did not get as far as the tests\n")
		} else if err != nil {
			return err
		}
		header = append(header, fmt.Sprintf("\n%s:\n%s", filepath.Base(dir), base)...)
		part, err := readResults(filepath.Join(dir, "results.jsonl"))
		if err != nil {
			return err
		}
		results = append(results, part...)
	}
	s := plant.Sum(len(changes), results)
	if err := os.MkdirAll(*out, 0o755); err != nil {
		return err
	}
	text := plant.Text(string(header), s, results)
	fmt.Print(text)
	if err := writeJSON(filepath.Join(*out, "summary.json"), s); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(*out, "report.txt"), []byte(text), 0o644)
}

// readResults reads the lines of one part; a part that has none yet is empty.
func readResults(path string) (out []plant.Result, err error) {
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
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
