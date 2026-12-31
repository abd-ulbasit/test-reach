// Package drive runs one whole test run: start the servers, run every test alone in its own
// process, one after another, and, while recording, mark where each test ends.
//
// The recorded run and the run that establishes the truth use this same code and the same
// environment, so that they differ only in the programs and the recorder. If they differed in
// more, a test could break for a reason the recording never saw.
package drive

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Server is a process that keeps running over all tests.
type Server struct {
	Path string
	Dir  string
	Addr string // the address it listens on, "" for a server that does not listen
}

// Test is one test and how to run it alone.
type Test struct {
	Name string
	Bin  string
	Args []string
	Dir  string
}

// Spec is one run.
type Spec struct {
	Servers []Server
	Tests   []Test
	Env     []string // the whole environment of every server and test
	Empty   []string // folders that are emptied before each test: its home, temp and work
	Work    string   // a fresh folder for server logs
	Fresh   bool     // start the servers anew for every test, as recording needs
	Reach   string   // reach program to call "mark" on, "" when not recording
	Out     string   // result file
}

// Result is how one test ended.
type Result struct {
	Name   string
	OK     bool
	Millis int64
	Output string `json:",omitempty"` // the end of the output of a failed test
}

// Run does the whole run. A server that does not come up is not an error: its tests fail,
// which is what the change under test did.
func Run(s Spec) ([]Result, error) {
	if err := os.MkdirAll(s.Work, 0o755); err != nil {
		return nil, err
	}
	stop := func() {}
	defer func() { stop() }()
	if !s.Fresh {
		var err error
		if err = empty(s.Empty); err == nil {
			stop, err = start(s)
		}
		if err != nil {
			return nil, err
		}
	}
	if err := s.mark("setup", "-setup"); err != nil {
		return nil, err
	}
	var results []Result
	for _, t := range s.Tests {
		r, err := s.test(t)
		if err != nil {
			return nil, err
		}
		results = append(results, r)
	}
	return results, nil
}

// test runs one test. With fresh servers, what an earlier test made a server load cannot be
// missing from the record of a test that only reads it.
func (s Spec) test(t Test) (Result, error) {
	if err := empty(s.Empty); err != nil {
		return Result{}, err
	}
	stop := func() {}
	if s.Fresh {
		var err error
		if stop, err = start(s); err != nil {
			return Result{}, err
		}
	}
	r := one(s.Env, t)
	stop()
	status := "pass"
	if !r.OK {
		status = "fail"
	}
	return r, s.mark(t.Name, "-status", status)
}

func (s Spec) mark(name string, args ...string) error {
	if s.Reach == "" {
		return nil
	}
	cmd := exec.Command(s.Reach, append([]string{"mark", name}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("reach mark %s: %w: %s", name, err, out)
	}
	return nil
}

func empty(dirs []string) error {
	for _, d := range dirs {
		removeAll(d)
		if err := os.MkdirAll(d, 0o755); err != nil {
			return err
		}
	}
	return nil
}

// start brings the servers up in order. stop kills them. The stop is never nil.
func start(s Spec) (stop func(), err error) {
	var running []*exec.Cmd
	var exited []chan struct{}
	stop = func() {
		for i, c := range running {
			c.Process.Kill()
			<-exited[i]
		}
	}
	for i, server := range s.Servers {
		if err := free(server.Addr); err != nil {
			return stop, err
		}
		log, err := os.Create(filepath.Join(s.Work, fmt.Sprintf("server%d.log", i)))
		if err != nil {
			return stop, err
		}
		cmd := exec.Command(server.Path)
		cmd.Dir, cmd.Env, cmd.Stdout, cmd.Stderr = server.Dir, s.Env, log, log
		err = cmd.Start()
		log.Close()
		if err != nil {
			return stop, fmt.Errorf("start %s: %w", server.Path, err)
		}
		done := make(chan struct{})
		go func() { cmd.Wait(); close(done) }()
		running, exited = append(running, cmd), append(exited, done)
		if server.Addr != "" {
			Await(server.Addr, done, 5*time.Second)
		} else {
			time.Sleep(150 * time.Millisecond) // lets its loop begin before the test
		}
	}
	return stop, nil
}

// free refuses a port that something still listens on: a test would talk to the wrong server.
func free(addr string) error {
	if addr == "" {
		return nil
	}
	l, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("the port of a server is taken, perhaps by one left from a stopped run: %w", err)
	}
	return l.Close()
}

// Await returns when something listens at addr, the process has ended or the time is over.
func Await(addr string, exited <-chan struct{}, limit time.Duration) {
	for end := time.Now().Add(limit); time.Now().Before(end); {
		if c, err := net.DialTimeout("tcp", addr, 100*time.Millisecond); err == nil {
			c.Close()
			return
		}
		select {
		case <-exited:
			return
		case <-time.After(5 * time.Millisecond):
		}
	}
}

func one(env []string, t Test) Result {
	r := Result{Name: t.Name}
	cmd := exec.Command(t.Bin, t.Args...)
	cmd.Dir, cmd.Env = t.Dir, env
	var out strings.Builder
	cmd.Stdout, cmd.Stderr = &out, &out
	cmd.WaitDelay = 2 * time.Second
	begin := time.Now()
	err := runLimited(cmd, 30*time.Second)
	r.Millis = time.Since(begin).Milliseconds()
	r.OK = err == nil
	if !r.OK {
		r.Output = last(out.String()+"\n"+err.Error(), 800)
	}
	return r
}

func runLimited(cmd *exec.Cmd, limit time.Duration) error {
	if err := cmd.Start(); err != nil {
		return err
	}
	timer := time.AfterFunc(limit, func() { cmd.Process.Kill() })
	defer timer.Stop()
	return cmd.Wait()
}

// removeAll also removes what a test made read-only.
func removeAll(dir string) {
	filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err == nil && d.IsDir() {
			os.Chmod(p, 0o755)
		}
		return nil
	})
	os.RemoveAll(dir)
}

func last(s string, n int) string {
	if len(s) > n {
		return s[len(s)-n:]
	}
	return s
}

// Write stores results, one JSON array.
func Write(path string, results []Result) error {
	data, err := json.Marshal(results)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}
