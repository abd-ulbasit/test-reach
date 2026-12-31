package record

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, dir string, seq, version int) {
	t.Helper()
	b := fmt.Sprintf(`{"Version": %d, "Seq": %d}`, version, seq)
	if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("%04d.json", seq)), []byte(b), 0o644); err != nil {
		t.Fatal(err)
	}
}

// A recording with a hole in it would let the tests of the lost record be skipped.
func TestAMissingRecordIsAnError(t *testing.T) {
	d := t.TempDir()
	write(t, d, 0, Version)
	write(t, d, 2, Version)
	if _, err := ReadDir(d); err == nil || !strings.Contains(err.Error(), "missing") {
		t.Errorf("%v", err)
	}
}

// A field may have changed its meaning.
func TestARecordOfAnotherVersionIsAnError(t *testing.T) {
	for _, v := range []int{Version - 1, Version + 1} {
		d := t.TempDir()
		write(t, d, 0, v)
		if _, err := ReadDir(d); err == nil || !strings.Contains(err.Error(), "version") {
			t.Errorf("version %d: %v", v, err)
		}
	}
}
