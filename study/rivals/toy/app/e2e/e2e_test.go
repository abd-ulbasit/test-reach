package e2e

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestServer(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "server")
	if out, err := exec.Command("go", "build", "-o", bin, "../cmd/server").CombinedOutput(); err != nil {
		t.Fatal(string(out))
	}
	out, err := exec.Command(bin).Output()
	if err != nil || string(out) != "hello" {
		t.Fatal(string(out), err)
	}
}

func TestCases(t *testing.T) {
	es, err := os.ReadDir("testdata/cases")
	if err != nil || len(es) != 1 {
		t.Fatal(len(es), err)
	}
}

func TestEnv(t *testing.T) {
	if os.Getenv("MODE") == "broken" {
		t.Fatal("broken")
	}
}
