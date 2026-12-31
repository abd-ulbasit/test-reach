package snap

// A snapshot is saved as one compressed file.

import (
	"bufio"
	"compress/gzip"
	"encoding/gob"
	"errors"
	"fmt"
	"io"
	"os"
)

const fileMagic = "reach snapshot 1\n"

// Save writes the snapshot to a file.
func (s *Snapshot) Save(file string) (err error) {
	f, err := os.Create(file)
	if err != nil {
		return fmt.Errorf("saving the snapshot: %w", err)
	}
	defer func() {
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			err = fmt.Errorf("saving the snapshot %s: %w", file, err)
		}
	}()
	if _, err := io.WriteString(f, fileMagic); err != nil {
		return err
	}
	z, err := gzip.NewWriterLevel(f, gzip.BestSpeed)
	if err != nil {
		return err
	}
	if err := gob.NewEncoder(z).Encode(s); err != nil {
		return err
	}
	return z.Close()
}

// Load reads a snapshot. A file that is cut short or of another format is an error.
func Load(file string) (*Snapshot, error) {
	s, err := load(file)
	if err != nil {
		return nil, fmt.Errorf("reading the snapshot %s: %w", file, err)
	}
	return s, nil
}

func load(file string) (*Snapshot, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	r := bufio.NewReader(f)
	head := make([]byte, len(fileMagic))
	if _, err := io.ReadFull(r, head); err != nil || string(head) != fileMagic {
		return nil, errors.New("not a snapshot of this format")
	}
	z, err := gzip.NewReader(r)
	if err != nil {
		return nil, err
	}
	s := &Snapshot{}
	if err := gob.NewDecoder(z).Decode(s); err != nil {
		return nil, err
	}
	// Reading to the end checks the checksum of the compressed stream.
	if _, err := io.Copy(io.Discard, z); err != nil {
		return nil, err
	}
	if s.Version != version {
		return nil, fmt.Errorf("format version %d, this reach reads %d", s.Version, version)
	}
	return s, nil
}
