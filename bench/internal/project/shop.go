package project

import (
	"encoding/json"
	"fmt"
	"os/exec"
	"path/filepath"

	"testreach/bench/internal/change"
	"testreach/bench/internal/drive"
)

// Shop is the small end-to-end project under bench/projects/shop.
func Shop(source string) *Project {
	commands := []string{"shopd", "shopworker", "shopctl"}
	return &Project{
		Name:     "shop",
		Source:   source,
		Env:      map[string]string{"SHOP_REGION": "eu", "SHOP_CURRENCY": "EUR"},
		OtherEnv: map[string]string{"SHOP_REGION": "us", "SHOP_CURRENCY": "USD"},
		TestEnv:  []string{"SHOP_CURRENCY"},
		X:        "1.4.0",
		LinkDirs: []string{"fixtures"},
		Patterns: []string{"./cmd/...", "./e2e"},
		Binaries: []string{"shopd", "shopworker", "shopctl", "payd", "e2e"},
		Recorded: []string{"shopd", "shopworker", "shopctl", "e2e"},
		Pkgs:     []string{"./cmd/shopd", "./cmd/shopworker", "./cmd/shopctl"},
		Tests:    []string{"./e2e"},
		Outside:  "payd",
		build: func(p *Project, tree, bin string, c change.Change) error {
			// As "reach snap" builds it: the recorded program must be that very file.
			flags := []string{"-trimpath", "-buildvcs=false", "-ldflags", p.Ldflags(c), "-tags", c.Tags}
			for _, name := range append(commands, "payd") {
				args := append([]string{"build", "-o", filepath.Join(bin, name)}, flags...)
				if err := goCommand(tree, append(args, "./cmd/"+name)...); err != nil {
					return err
				}
			}
			args := append([]string{"test", "-c", "-vet=off", "-o", filepath.Join(bin, "e2e")}, flags...)
			return goCommand(tree, append(args, "./e2e")...)
		},
		list:    shopTests,
		servers: shopServers,
		Extra:   shopEnv,
	}
}

func shopServers(tree, bin, addr string) []drive.Server {
	return []drive.Server{
		{Path: filepath.Join(bin, "shopd"), Dir: tree, Addr: addr},
		{Path: filepath.Join(bin, "shopworker"), Dir: tree},
	}
}

func shopTests(tree, bin string) ([]drive.Test, error) {
	dir := filepath.Join(tree, "e2e")
	names, err := testNames(filepath.Join(bin, "e2e"), dir)
	var tests []drive.Test
	for _, n := range names {
		tests = append(tests, drive.Test{Name: n, Bin: filepath.Join(bin, "e2e"), Dir: dir,
			Args: []string{"-test.run", "^" + n + "$", "-test.timeout", "20s"}})
	}
	return tests, err
}

// shopEnv is what the shop's programs and tests need besides the stable variables. One test
// builds a program, so it gets the Go toolchain's caches.
func shopEnv(bin, work, addr, outsideAddr, signFile string, goEnv map[string]string) []string {
	return []string{"SHOP_CTL=" + filepath.Join(bin, "shopctl"), "SHOP_WORK=" + work, "SHOP_ADDR=" + addr,
		"PAY_ADDR=" + outsideAddr, "PAY_SIGN=" + signFile,
		"GOCACHE=" + goEnv["GOCACHE"], "GOMODCACHE=" + goEnv["GOMODCACHE"], "GOPATH=" + goEnv["GOPATH"],
		"GOTOOLCHAIN=local", "GOFLAGS=-buildvcs=false", "CGO_ENABLED=0"}
}

// GoEnv asks the go command where its parts are.
func GoEnv() (map[string]string, error) {
	out, err := exec.Command("go", "env", "-json", "GOROOT", "GOCACHE", "GOMODCACHE", "GOPATH").Output()
	if err != nil {
		return nil, fmt.Errorf("go env: %w", err)
	}
	var env map[string]string
	return env, json.Unmarshal(out, &env)
}
