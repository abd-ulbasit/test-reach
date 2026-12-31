// Package e2e tests the shop from outside: it only runs the client.
package e2e

import (
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func ctl(t *testing.T, verb, path string) string {
	t.Helper()
	cmd := exec.Command(os.Getenv("SHOP_CTL"), verb, path)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("shopctl %s %s: %v: %s", verb, path, err, stderr.String())
	}
	return strings.TrimSpace(string(out))
}

func want(t *testing.T, path, expected string) {
	t.Helper()
	if got := ctl(t, "get", path); got != expected {
		t.Fatalf("%s: got %q, want %q", path, got, expected)
	}
}

// eventually asks again until the answer is right.
func eventually(t *testing.T, path, expected string) {
	t.Helper()
	got := ""
	for end := time.Now().Add(2 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if got = ctl(t, "get", path); got == expected {
			return
		}
	}
	t.Fatalf("%s: still %q, want %q", path, got, expected)
}
