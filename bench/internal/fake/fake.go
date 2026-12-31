// Package fake stands in for reach while the real commands are built, so the benchmark can be
// tested itself. Its answers are known, so the report must show exactly what follows from them.
//
// Modes (REACH_FAKE): "skip" skips every test, "run" runs every test, "truth" runs the tests
// that the change under REACH_FAKE_CHANGE expects to break. With "-without ROW" the truth
// fake skips everything when ROW is the row of that change, so that teeth can be tested too.
package fake

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"

	"testreach/bench/internal/change"
	"testreach/bench/internal/reach"
)

// Main runs one command and returns the exit code.
func Main(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "fakereach: no command")
		return 2
	}
	commands := map[string]func([]string) error{
		"arm": arm, "record": record, "mark": mark, "snap": snap, "plan": plan,
	}
	run, ok := commands[args[0]]
	if !ok {
		fmt.Fprintf(os.Stderr, "fakereach: unknown command %q\n", args[0])
		return 2
	}
	if err := run(args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "fakereach %s: %v\n", args[0], err)
		return 1
	}
	return 0
}

// values returns every argument that follows the flag.
func values(args []string, flag string) []string {
	var out []string
	for i := 0; i+1 < len(args); i++ {
		if args[i] == flag {
			out = append(out, args[i+1])
		}
	}
	return out
}

func value(args []string, flag string) string {
	if v := values(args, flag); len(v) > 0 {
		return v[0]
	}
	return ""
}

func arm(args []string) error {
	data, err := os.ReadFile(args[0])
	if err != nil {
		return err
	}
	return os.WriteFile(value(args, "-o"), data, 0o755)
}

// record runs the command; marks write one small record each into the folder.
func record(args []string) error {
	dir := value(args, "-o")
	dash := slices.Index(args, "--")
	if dash < 0 || dir == "" {
		return fmt.Errorf("want -o DIR -- CMD")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	cmd := exec.Command(args[dash+1], args[dash+2:]...)
	cmd.Env = append(os.Environ(), "REACH_FAKE_DIR="+dir)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	return cmd.Run()
}

func mark(args []string) error {
	dir := os.Getenv("REACH_FAKE_DIR")
	if dir == "" {
		return fmt.Errorf("not inside record")
	}
	old, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil {
		return err
	}
	rec := map[string]any{"Version": 2, "Name": args[0], "Seq": len(old),
		"Status": value(args, "-status"), "Setup": slices.Contains(args, "-setup")}
	data, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, fmt.Sprintf("%05d.json", len(old))), data, 0o644)
}

func snap(args []string) error {
	data, err := json.Marshal(args)
	if err != nil {
		return err
	}
	return os.WriteFile(value(args, "-o"), data, 0o644)
}

// recorded is the test names found in the recording folders.
func recorded(dirs []string) ([]string, error) {
	names := map[string]bool{}
	for _, dir := range dirs {
		files, err := filepath.Glob(filepath.Join(dir, "*.json"))
		if err != nil {
			return nil, err
		}
		for _, f := range files {
			var r struct {
				Name  string
				Setup bool
			}
			data, err := os.ReadFile(f)
			if err == nil {
				err = json.Unmarshal(data, &r)
			}
			if err != nil {
				return nil, err
			}
			if !r.Setup {
				names[r.Name] = true
			}
		}
	}
	var out []string
	for n := range names {
		out = append(out, n)
	}
	sort.Strings(out)
	return out, nil
}

func plan(args []string) error {
	names, err := recorded(values(args, "-rec"))
	if err != nil {
		return err
	}
	choose, err := chooser(os.Getenv("REACH_FAKE"), value(args, "-without"))
	if err != nil {
		return err
	}
	p := reach.Plan{Old: "fake", New: "fake"}
	for _, n := range names {
		p.Tests = append(p.Tests, reach.Decision{Test: n, Run: choose(n)})
	}
	return json.NewEncoder(os.Stdout).Encode(p)
}

func chooser(mode, without string) (func(string) bool, error) {
	switch mode {
	case "skip":
		return func(string) bool { return false }, nil
	case "run":
		return func(string) bool { return true }, nil
	case "truth":
		var c change.Change
		data, err := os.ReadFile(os.Getenv("REACH_FAKE_CHANGE"))
		if err == nil {
			err = json.Unmarshal(data, &c)
		}
		if err != nil {
			return nil, fmt.Errorf("truth needs the change: %w", err)
		}
		return func(test string) bool {
			return (without == "" || without != c.Row) && slices.Contains(c.Expect, test)
		}, nil
	}
	return nil, fmt.Errorf("REACH_FAKE is %q, want skip, run or truth", mode)
}
