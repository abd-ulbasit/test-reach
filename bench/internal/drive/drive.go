// Package drive runs one whole test run: start the servers, run every test alone in its own
// process, one after another, and, while recording, mark where each test ends.
//
// The recorded run and the run that establishes the truth use this same code, so that they
// differ only in the programs and the recorder. If they differed in more, a test could break
// for a reason the recording never saw, or pass where the recorded one would not.
package drive

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Server is a process that keeps running over all tests.
type Server struct {
	Path      string
	Dir       string
	ReadyFile string // env variable naming a file the server writes its address into, "" for none
	AddrEnv   string // that address is given to later processes in this variable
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
	Servers  []Server
	Tests    []Test
	Env      []string // the whole environment of servers and tests, except the per-test folders
	Work     string   // a fresh folder for homes, temp files and addresses
	Parallel int      // tests at once; only without servers
	Fresh    bool     // start the servers anew for every test, as recording needs
	Reach    string   // reach program to call "mark" on, "" when not recording
	Out      string   // result file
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
	if s.Fresh {
		return fresh(s)
	}
	env, stop, err := start(s, s.Work)
	defer stop()
	if err != nil {
		return nil, err
	}
	if err := s.mark("setup", "-setup"); err != nil {
		return nil, err
	}
	if s.Parallel > 1 && len(s.Servers) == 0 && s.Reach == "" {
		return together(s, env), nil
	}
	var results []Result
	for i, t := range s.Tests {
		r := one(s, env, i, t)
		status := "pass"
		if !r.OK {
			status = "fail"
		}
		if err := s.mark(t.Name, "-status", status); err != nil {
			return nil, err
		}
		results = append(results, r)
	}
	return results, nil
}

// fresh gives every test its own servers: what an earlier test made a server load must not be
// missing from the record of a test that only reads it.
func fresh(s Spec) ([]Result, error) {
	if err := s.mark("setup", "-setup"); err != nil {
		return nil, err
	}
	var results []Result
	for i, t := range s.Tests {
		dir := filepath.Join(s.Work, fmt.Sprintf("servers%d", i))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, err
		}
		env, stop, err := start(s, dir)
		if err != nil {
			stop()
			return nil, err
		}
		r := one(s, env, i, t)
		stop()
		status := "pass"
		if !r.OK {
			status = "fail"
		}
		if err := s.mark(t.Name, "-status", status); err != nil {
			return nil, err
		}
		results = append(results, r)
	}
	return results, nil
}

func together(s Spec, env []string) []Result {
	results := make([]Result, len(s.Tests))
	next := make(chan int)
	done := make(chan bool)
	for range s.Parallel {
		go func() {
			for i := range next {
				results[i] = one(s, env, i, s.Tests[i])
			}
			done <- true
		}()
	}
	for i := range s.Tests {
		next <- i
	}
	close(next)
	for range s.Parallel {
		<-done
	}
	return results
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

// start brings the servers up in order. stop kills them.
func start(s Spec, work string) (env []string, stop func(), err error) {
	env = append([]string{}, s.Env...)
	var running []*exec.Cmd
	stop = func() {
		for _, c := range running {
			c.Process.Kill()
			c.Wait()
		}
	}
	for i, server := range s.Servers {
		log, err := os.Create(filepath.Join(work, fmt.Sprintf("server%d.log", i)))
		if err != nil {
			return env, stop, err
		}
		cmd := exec.Command(server.Path)
		cmd.Dir, cmd.Stdout, cmd.Stderr = server.Dir, log, log
		addr := filepath.Join(work, fmt.Sprintf("server%d.addr", i))
		cmd.Env = append(env, "HOME="+work, "TMPDIR="+work)
		if server.ReadyFile != "" {
			cmd.Env = append(cmd.Env, server.ReadyFile+"="+addr)
		}
		err = cmd.Start()
		log.Close()
		if err != nil {
			return env, stop, fmt.Errorf("start %s: %w", server.Path, err)
		}
		running = append(running, cmd)
		if server.ReadyFile != "" {
			env = append(env, server.AddrEnv+"="+awaitFile(addr, 5*time.Second))
		} else {
			time.Sleep(150 * time.Millisecond) // lets its loop begin before the first test
		}
	}
	return env, stop, nil
}

func awaitFile(path string, limit time.Duration) string {
	for end := time.Now().Add(limit); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		if b, err := os.ReadFile(path); err == nil && len(b) > 0 {
			return string(b)
		}
	}
	return "127.0.0.1:1" // nothing listens here
}

// one runs a single test with its own empty home, temp and work folder.
func one(s Spec, env []string, i int, t Test) Result {
	r := Result{Name: t.Name}
	dir := filepath.Join(s.Work, fmt.Sprintf("t%d", i))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		r.Output = err.Error()
		return r
	}
	defer removeAll(dir)
	cmd := exec.Command(t.Bin, t.Args...)
	cmd.Dir = t.Dir
	cmd.Env = append(append([]string{}, env...), "HOME="+dir, "TMPDIR="+dir, "SHOP_WORK="+dir)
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
