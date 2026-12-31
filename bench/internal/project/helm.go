package project

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"testreach/bench/internal/change"
	"testreach/bench/internal/drive"
)

// helmPackages are the 24 packages of the earlier study, so that numbers can be compared.
var helmPackages = strings.Fields(`pkg/engine pkg/strvals pkg/chart/common pkg/chart/common/util
pkg/chart/v2 pkg/chart/v2/util pkg/chart/v2/loader pkg/chart/v2/lint pkg/chart/v2/lint/rules
pkg/repo/v1 pkg/downloader pkg/getter pkg/provenance pkg/cli pkg/cli/values pkg/release/v1
pkg/release/v1/util pkg/storage pkg/storage/driver internal/chart/v3/loader internal/chart/v3/util
internal/chart/v3/lint/rules internal/release/v2 internal/plugin`)

// flakyBeforeAnyChange failed in the earlier study without any change (exit codes 0, 0, 2).
var flakyBeforeAnyChange = []string{"internal/plugin:TestRuntimeExtismV1InvokePlugin"}

func testBinary(pkg string) string { return strings.ReplaceAll(pkg, "/", "%") + ".test" }

// Helm is Helm's unit tests, each alone in its own process. source must be prepared by
// PrepareHelm.
func Helm(source string) *Project {
	p := &Project{
		Name:     "helm",
		Source:   source,
		Env:      map[string]string{"HELM_DEBUG": "false", "HELM_NAMESPACE": "default"},
		OtherEnv: map[string]string{"HELM_DEBUG": "true", "HELM_NAMESPACE": "zz"},
		TestEnv:  []string{"HELM_DEBUG", "HELM_NAMESPACE"},
		Parallel: 3,
		build:    buildHelm,
		list:     helmTests,
	}
	for _, pkg := range helmPackages {
		p.Binaries = append(p.Binaries, testBinary(pkg))
		p.Recorded = append(p.Recorded, testBinary(pkg))
		p.Patterns = append(p.Patterns, "./"+pkg)
		p.Tests = append(p.Tests, "./"+pkg)
	}
	return p
}

func buildHelm(p *Project, tree, bin string, c change.Change) error {
	for _, pkg := range helmPackages {
		err := goCommand(tree, "test", "-c", "-mod=vendor", "-vet=off", "-p", "3",
			"-tags", c.Tags, "-ldflags", p.Ldflags(c), "-o", filepath.Join(bin, testBinary(pkg)), "./"+pkg)
		if err != nil {
			return err
		}
	}
	return nil
}

func helmTests(tree, bin string) ([]drive.Test, error) {
	var tests []drive.Test
	for _, pkg := range helmPackages {
		file, dir := filepath.Join(bin, testBinary(pkg)), filepath.Join(tree, pkg)
		names, err := testNames(file, dir)
		if err != nil {
			return nil, fmt.Errorf("package %s: %w", pkg, err)
		}
		for _, n := range names {
			if slices.Contains(flakyBeforeAnyChange, pkg+":"+n) {
				continue
			}
			tests = append(tests, drive.Test{Name: pkg + ":" + n, Bin: file, Dir: dir,
				Args: []string{"-test.run", "^" + n + "$", "-test.timeout", "20s"}})
		}
	}
	return tests, nil
}
