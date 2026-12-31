// Package textid gives a linked program a number made from the names and sizes of its functions.
//
// It exists so that a recording and a snapshot can tell whether they describe the same link.
// If it were wrong, a recording of one version could be used to skip tests of another.
package textid

import (
	"crypto/sha256"
	"debug/elf"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
)

// Of returns the number of the program at path: SHA-256 over the sorted lines "name size"
// of all function symbols in .text.
func Of(path string) (string, error) {
	f, err := elf.Open(path)
	if err != nil {
		return "", fmt.Errorf("text id of %s: %w", path, err)
	}
	defer f.Close()
	syms, err := f.Symbols()
	if err != nil {
		return "", fmt.Errorf("text id of %s: symbols: %w", path, err)
	}
	var lines []string
	for _, s := range syms {
		i := int(s.Section)
		if elf.ST_TYPE(s.Info) != elf.STT_FUNC || i >= len(f.Sections) || f.Sections[i].Name != ".text" {
			continue
		}
		lines = append(lines, fmt.Sprintf("%s %d\n", s.Name, s.Size))
	}
	if len(lines) == 0 {
		return "", fmt.Errorf("text id of %s: no function symbols in .text", path)
	}
	sort.Strings(lines)
	sum := sha256.Sum256([]byte(strings.Join(lines, "")))
	return hex.EncodeToString(sum[:]), nil
}
