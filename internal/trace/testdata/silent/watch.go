package main

import (
	"io"
	"os"
	"strings"
	"syscall"

	"td/mk"
)

// watch asks to be told about new files in a folder. The answer waits for one and gives its name.
func watch(dir string) func() string {
	fd, err := syscall.InotifyInit1(syscall.IN_CLOEXEC)
	must(err)
	_, err = syscall.InotifyAddWatch(fd, dir, syscall.IN_CREATE)
	must(err)
	return func() string {
		b := make([]byte, 4096)
		n, err := syscall.Read(fd, b)
		must(err)
		return strings.TrimRight(string(b[syscall.SizeofInotifyEvent:n]), "\x00")
	}
}

// told learns the name of a file that somebody outside makes.
func told(dir string) string {
	next := watch(dir)
	must(os.WriteFile(dir+".watched", nil, 0o644))
	return next()
}

// toldLater does the same with a mark in between.
func toldLater(dir string) string {
	mk.Mark("setup", true)
	next := watch(dir)
	mk.Mark("one", false)
	must(os.WriteFile(dir+".watched", nil, 0o644))
	name := next()
	mk.Mark("two", false)
	return name
}

// replaced holds a file open while the run itself puts another one in its place, and then reads
// the old one.
func replaced(p string) string {
	mk.Mark("setup", true)
	f, err := os.Open(p)
	must(err)
	mk.Mark("one", false)
	must(os.WriteFile(p+".tmp", []byte("mine"), 0o644))
	must(os.Rename(p+".tmp", p))
	mk.Mark("two", false)
	b, err := io.ReadAll(f)
	must(err)
	mk.Mark("three", false)
	return string(b)
}
