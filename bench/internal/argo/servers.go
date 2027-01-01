package argo

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Restart stops the shared servers and starts them again.
func (m *Machine) Restart() error {
	if err := run(m.work("down.log"), 5*time.Minute, m.src(), m.script("down.sh")); err != nil {
		return err
	}
	err := run(m.work("up.log"), 10*time.Minute, m.src(), m.script("up.sh"))
	if err != nil && m.id != "" {
		os.WriteFile(filepath.Join(m.logs(), "up.log"), []byte(Tail(m.work("up.log"), 100_000)), 0o644)
	}
	return err
}

// Run runs one test in its own process, as run-slice.sh does. The limit is set inside the
// root shell, or it could not stop the test.
func (m *Machine) Run(test, label string, limit time.Duration) bool {
	dir := filepath.Join(m.Out, "logs", m.id)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		fmt.Println("run", test, err)
		return false
	}
	log := filepath.Join(dir, label+"-"+test+".log")
	f, err := os.Create(log)
	if err != nil {
		fmt.Println("run", test, err)
		return false
	}
	defer f.Close()
	args := append([]string{"env", "-i"}, m.env...)
	args = append(args, "timeout", "-k", "10", strconv.Itoa(int(limit.Seconds())), "bash", m.script("run-one.sh"), test)
	ctx, cancel := context.WithTimeout(context.Background(), limit+time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "sudo", args...)
	cmd.Stdout, cmd.Stderr, cmd.WaitDelay = f, f, 20*time.Second
	err = cmd.Run()
	text, readErr := os.ReadFile(log)
	if err == nil && readErr == nil && Passed(string(text), test) {
		os.Remove(log)
		return true
	}
	// Keep the end of both logs.
	os.WriteFile(log, []byte(Tail(log, 200_000)), 0o644)
	servers := filepath.Join(m.Root, "work", "logs", "servers.log")
	os.WriteFile(filepath.Join(dir, label+"-"+test+".servers.log"), []byte(Tail(servers, 100_000)), 0o644)
	return false
}

// Passed reads the output of a test program. A test that skips itself has not failed.
func Passed(output, test string) bool {
	return strings.Contains(output, "--- PASS: "+test+" ") || strings.Contains(output, "--- SKIP: "+test+" ")
}
