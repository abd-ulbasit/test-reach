package gen

import (
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// toolDirs hold the code of the tool under test, benchDirs the judge and its generator. The
// seed comes from all of them, so that a change of either is judged on changes nobody has seen.
var (
	toolDirs  = []string{"cmd/reach", "internal"}
	benchDirs = []string{"bench/cmd", "bench/internal", "bench/projects", "bench/bench.sh"}
)

// HashDirs hashes every file under the folders (relative to root) that keep accepts.
func HashDirs(root string, dirs []string, keep func(path string) bool) (sum [32]byte, files int, err error) {
	var lines []string
	for _, dir := range dirs {
		err = filepath.WalkDir(filepath.Join(root, dir), func(path string, d fs.DirEntry, err error) error {
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			if err != nil || !d.Type().IsRegular() || !keep(path) {
				return err
			}
			data, err := os.ReadFile(path)
			rel, _ := filepath.Rel(root, path)
			lines = append(lines, fmt.Sprintf("%s %x\n", filepath.ToSlash(rel), sha256.Sum256(data)))
			return err
		})
		if err != nil {
			return sum, 0, err
		}
	}
	sort.Strings(lines)
	return sha256.Sum256([]byte(strings.Join(lines, ""))), len(lines), nil
}

// Versions says what is judged and by what.
type Versions struct {
	Seed        int64
	Tool, Bench string // short hashes
	Files       int    // Go files of the tool
}

// Seed is made from the tool, the benchmark, the settings files of the rule and a round number.
func Seed(root string, round int, settings []string) (Versions, error) {
	goFile := func(p string) bool { return strings.HasSuffix(p, ".go") }
	tool, files, err := HashDirs(root, toolDirs, goFile)
	if err != nil {
		return Versions{}, fmt.Errorf("hash the tool's sources: %w", err)
	}
	if files == 0 {
		return Versions{}, fmt.Errorf("no Go files of the tool under %s", root)
	}
	bench, _, err := HashDirs(root, benchDirs, func(string) bool { return true })
	if err != nil {
		return Versions{}, fmt.Errorf("hash the benchmark: %w", err)
	}
	all := append(tool[:], bench[:]...)
	for _, path := range settings {
		data, err := os.ReadFile(path)
		if err != nil {
			return Versions{}, fmt.Errorf("read the settings of the rule: %w", err)
		}
		sum := sha256.Sum256(data)
		all = append(all, sum[:]...)
	}
	mixed := sha256.Sum256(append(all, fmt.Sprintf("round %d", round)...))
	return Versions{Seed: int64(binary.BigEndian.Uint64(mixed[:8]) >> 1), Files: files,
		Tool: fmt.Sprintf("%x", tool[:6]), Bench: fmt.Sprintf("%x", bench[:6])}, nil
}
