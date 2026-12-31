package objects

// Tables are cached under the hash of the archive and of the running program: a repaired
// reader never gets what the old one made. A second snapshot only reads what changed.
// A cache file carries a checksum; one that does not match is read again from the archive,
// which gives the same answer, only slower.

import (
	"bytes"
	"crypto/sha256"
	"encoding/gob"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
)

// toolID is the hash of the running program.
var toolID = sync.OnceValues(func() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	b, err := os.ReadFile(exe)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), nil
})

func sortedCopy(l []string) []string {
	s := slices.Clone(l)
	slices.Sort(s)
	return s
}

// readTable gives the table of one package archive. dir may be empty: no cache.
func readTable(file, pkg, dir string) (*table, error) {
	b, err := os.ReadFile(file)
	if err != nil {
		return nil, fmt.Errorf("reading the archive of %s: %w", pkg, err)
	}
	var cached string
	if dir != "" {
		// The package path is part of the keys of file-local symbols.
		sum := sha256.Sum256(append(b, "\x00"+pkg...))
		tool, err := toolID()
		if err != nil {
			return nil, fmt.Errorf("hashing the running program for the table cache: %w", err)
		}
		cached = filepath.Join(dir, hex.EncodeToString(sum[:])+"."+tool)
		if t := loadTable(cached); t != nil {
			return t, nil
		}
	}
	a, err := parseArchive(b)
	if err != nil {
		return nil, fmt.Errorf("archive of %s (%s): %w", pkg, file, err)
	}
	t, err := newTable(a, pkg)
	if err != nil {
		return nil, fmt.Errorf("archive of %s (%s): %w", pkg, file, err)
	}
	if cached != "" {
		if err := saveTable(cached, t); err != nil {
			return nil, fmt.Errorf("caching the table of %s: %w", pkg, err)
		}
	}
	return t, nil
}

func loadTable(file string) *table {
	b, err := os.ReadFile(file)
	if err != nil || len(b) < 32 || Hash(b[:32]) != sha256.Sum256(b[32:]) {
		return nil
	}
	t := &table{}
	if gob.NewDecoder(bytes.NewReader(b[32:])).Decode(t) != nil {
		return nil
	}
	return t
}

func saveTable(file string, t *table) error {
	var buf bytes.Buffer
	buf.Write(make([]byte, 32))
	if err := gob.NewEncoder(&buf).Encode(t); err != nil {
		return err
	}
	b := buf.Bytes()
	sum := sha256.Sum256(b[32:])
	copy(b, sum[:])
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(file), "tmp")
	if err != nil {
		return err
	}
	_, werr := tmp.Write(b)
	if cerr := tmp.Close(); werr == nil {
		werr = cerr
	}
	if werr != nil {
		os.Remove(tmp.Name())
		return werr
	}
	return os.Rename(tmp.Name(), file)
}
