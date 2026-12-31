package drive

import (
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func script(t *testing.T, dir, name, body string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

// Every test starts with exactly the listed environment and empty folders.
func TestOneEnvironmentAndEmptyFolders(t *testing.T) {
	dir := t.TempDir()
	home := filepath.Join(dir, "home")
	bin := script(t, dir, "test.sh", "test ! -e \"$HOME/left\" || exit 1\n: >\"$HOME/left\"\n/usr/bin/env >&2\nexit 1\n")
	spec := Spec{Env: []string{"HOME=" + home, "ONLY=this"}, Empty: []string{home}, Work: filepath.Join(dir, "work"),
		Tests: []Test{{Name: "a", Bin: bin, Dir: dir}, {Name: "b", Bin: bin, Dir: dir}}}
	results, err := Run(spec)
	if err != nil || len(results) != 2 {
		t.Fatal(results, err)
	}
	for _, r := range results {
		if !strings.Contains(r.Output, "ONLY=this") || strings.Contains(r.Output, "USER=") {
			t.Fatalf("%s: the environment is not the listed one, or the folder was not empty: %q", r.Name, r.Output)
		}
	}
}

// A server left from a stopped run must not answer for the new one.
func TestTakenPortIsAnError(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	dir := t.TempDir()
	_, err = Run(Spec{Work: dir, Servers: []Server{{Path: script(t, dir, "s.sh", "exit 0\n"), Dir: dir, Addr: l.Addr().String()}}})
	if err == nil || !strings.Contains(err.Error(), "taken") {
		t.Fatal(err)
	}
}
