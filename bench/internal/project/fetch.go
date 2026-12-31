package project

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const (
	helmRepository = "https://github.com/helm/helm"
	helmCommit     = "7e037620bf06dcf6611b887c41b9d772b285a168"
)

// PrepareHelm fetches Helm once into dir, with its libraries vendored so that they can be
// changed too, and returns the tree.
func PrepareHelm(dir string) (string, error) {
	tree := filepath.Join(dir, helmCommit)
	done := filepath.Join(dir, helmCommit+".ready")
	if _, err := os.Stat(done); err == nil {
		return tree, nil
	}
	if err := os.RemoveAll(tree); err != nil {
		return "", err
	}
	if err := fetch(helmRepository, helmCommit, tree); err != nil {
		return "", fmt.Errorf("fetch Helm: %w", err)
	}
	if err := goCommand(tree, "mod", "vendor"); err != nil {
		return "", fmt.Errorf("vendor Helm: %w", err)
	}
	return tree, os.WriteFile(done, nil, 0o644)
}

// fetch checks out one commit. git verifies the content against the full hash and does not
// write outside the folder. The .git folder is removed: the tree is copied for every slot and
// compared after every change.
func fetch(repository, commit, tree string) error {
	if err := os.MkdirAll(tree, 0o755); err != nil {
		return err
	}
	for _, args := range [][]string{
		{"init", "-q"},
		{"fetch", "-q", "--depth", "1", repository, commit},
		{"checkout", "-q", "FETCH_HEAD"},
	} {
		if _, err := git(tree, args...); err != nil {
			return err
		}
	}
	head, err := git(tree, "rev-parse", "HEAD")
	if err != nil {
		return err
	}
	if head != commit {
		return fmt.Errorf("checked out %s, want %s", head, commit)
	}
	return os.RemoveAll(filepath.Join(tree, ".git"))
}

func git(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, lastBytes(out, 1000))
	}
	return strings.TrimSpace(string(out)), nil
}
