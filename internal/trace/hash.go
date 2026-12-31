//go:build linux && (arm64 || amd64)

package trace

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"syscall"

	"testreach/internal/trace/arm"
	"testreach/internal/trace/book"
)

const maxHashed = 1 << 30

var le = binary.LittleEndian.Uint64

type fileID struct {
	dev, ino    uint64
	size, ctime int64
}

func idOf(info os.FileInfo) fileID {
	s := info.Sys().(*syscall.Stat_t)
	return fileID{uint64(s.Dev), s.Ino, s.Size, s.Ctim.Nano()}
}

// inode names a file while something holds it open, whatever happens to its name and content.
type inode struct{ dev, ino uint64 }

func inodeOf(info os.FileInfo) inode {
	s := info.Sys().(*syscall.Stat_t)
	return inode{uint64(s.Dev), s.Ino}
}

func identify(path string) (fileID, error) {
	info, err := os.Stat(path)
	if err != nil {
		return fileID{}, err
	}
	return idOf(info), nil
}

// files hashes what programs read, beside the tracing, each content once.
type files struct {
	cache map[fileID]book.Sum
	busy  chan struct{}
}

func newFiles() *files { return &files{cache: map[fileID]book.Sum{}, busy: make(chan struct{}, 4)} }

// sum starts hashing f and closes it. The open file keeps the content reachable even if the
// name is renamed over; a change in place makes the result an error.
func (fs *files) sum(f *os.File, name string) book.Sum {
	info, err := f.Stat()
	if err != nil {
		f.Close()
		return failed(fmt.Errorf("hash %s: %w", name, err))
	}
	id := idOf(info)
	if s := fs.cache[id]; s != nil {
		f.Close()
		return s
	}
	// An armed program stands for its original.
	if orig, ok := arm.Original(f, info.Size()); ok {
		f.Close()
		fs.cache[id] = func() (string, error) { return orig, nil }
		return fs.cache[id]
	}
	var sum string
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer f.Close()
		fs.busy <- struct{}{}
		defer func() { <-fs.busy }()
		sum, err = hashReader(f)
		// Renaming or removing a file changes its change time but not its content.
		if after, e := f.Stat(); err == nil && (e != nil || after.Size() != info.Size() || !after.ModTime().Equal(info.ModTime())) {
			err = fmt.Errorf("it changed while it was read")
		}
		if err != nil {
			sum, err = "", fmt.Errorf("hash %s: %w", name, err)
		}
	}()
	fs.cache[id] = func() (string, error) { <-done; return sum, err }
	return fs.cache[id]
}

func failed(err error) book.Sum { return func() (string, error) { return "", err } }

func hashReader(r io.Reader) (string, error) {
	h := sha256.New()
	if _, err := io.Copy(h, r); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
