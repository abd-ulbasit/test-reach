package objects

// The body of a program is its file with the build ids blanked. The go command derives those
// from the sources, so a comment gives another file; anything else that differs is a change.

import (
	"bytes"
	"crypto/sha256"
	"debug/elf"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// BuildID is what `go tool buildid` says about a file.
func BuildID(goCommand string, env []string, file string) (string, error) {
	cmd := exec.Command(goCommand, "tool", "buildid", file)
	cmd.Env = env
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("reading the build id of %s: %w", file, err)
	}
	return strings.TrimSpace(string(out)), nil
}

// hashes gives the hash of a program and the hash of its body.
func hashes(file, buildID string) (whole, body string, err error) {
	b, err := os.ReadFile(file)
	if err != nil {
		return "", "", fmt.Errorf("hashing the built program: %w", err)
	}
	sum := sha256.Sum256(b)
	whole = hex.EncodeToString(sum[:])
	if buildID == "" {
		return "", "", fmt.Errorf("the program %s has no build id", file)
	}
	// The GNU note holds a hash of the Go build id, when the linker wrote one.
	f, err := elf.NewFile(bytes.NewReader(b))
	if err != nil {
		return "", "", fmt.Errorf("reading the built program %s: %w", file, err)
	}
	if note := f.Section(".note.gnu.build-id"); note != nil && note.Offset+note.Size <= uint64(len(b)) {
		clear(b[note.Offset : note.Offset+note.Size])
	}
	// The id of the whole program, and the two parts of its main package wherever they stand.
	ids := append([]string{buildID}, strings.Split(buildID, "/")...)
	for _, id := range ids {
		b = bytes.ReplaceAll(b, []byte(id), make([]byte, len(id)))
	}
	sum = sha256.Sum256(b)
	return whole, hex.EncodeToString(sum[:]), nil
}
