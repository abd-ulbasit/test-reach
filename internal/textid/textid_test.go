package textid

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// build compiles one program for linux/arm64 whose function f has the given body.
func build(t *testing.T, body string, flags ...string) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range map[string]string{
		"go.mod":  "module p\n\ngo 1.26\n",
		"main.go": "package main\n\n//go:noinline\nfunc f(n int) int { " + body + " }\n\nfunc main() { println(f(len([]string{}))) }\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	out := filepath.Join(dir, "program")
	cmd := exec.Command("go", append(append([]string{"build", "-trimpath"}, flags...), "-o", out, ".")...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOOS=linux", "GOARCH=arm64", "CGO_ENABLED=0", "GOWORK=off", "GOFLAGS=")
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatal(err, string(b))
	}
	return out
}

func of(t *testing.T, path string) string {
	t.Helper()
	id, err := Of(path)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestOf(t *testing.T) {
	short := build(t, "return n + 7")
	a := of(t, short)
	if len(a) != 64 || a != of(t, build(t, "return n + 7")) {
		t.Errorf("one source, two builds: %q", a)
	}
	// The same names, one function longer: only the sizes tell.
	if a == of(t, build(t, "for i := range n { n += i*i%7 + i*3%11 + i*5%13 }; return n")) {
		t.Error("a longer function has the same id")
	}
	// What the id cannot tell, and why nothing may use it to tell versions apart.
	if a != of(t, build(t, "return n + 8")) {
		t.Error("another constant changed the id: the comment on Of is out of date")
	}
}

func TestOfRefuses(t *testing.T) {
	if _, err := Of(build(t, "return n", "-ldflags=-s")); err == nil {
		t.Error("a stripped program has an id")
	}
	file := filepath.Join(t.TempDir(), "text")
	if err := os.WriteFile(file, []byte("not a program"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Of(file); err == nil || !strings.Contains(err.Error(), file) {
		t.Errorf("a text file: %v", err)
	}
}
