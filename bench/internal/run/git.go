package run

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// Every version the tool sees is a commit, as in a real project: "reach snap" wants a
// repository, and the file list of a version may come from it. Added files must be in the
// commit, also those a .gitignore of the project would leave out.

const baseTag = "bench-base"

func git(tree string, args ...string) error {
	cmd := exec.Command("git", args...)
	cmd.Dir = tree
	// A fixed author and date: two runs must make the same commits, whoever runs them.
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=bench", "GIT_AUTHOR_EMAIL=bench@localhost",
		"GIT_COMMITTER_NAME=bench", "GIT_COMMITTER_EMAIL=bench@localhost",
		"GIT_AUTHOR_DATE=2000-01-01T00:00:00Z", "GIT_COMMITTER_DATE=2000-01-01T00:00:00Z",
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null")
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("git %s in %s: %w: %s", strings.Join(args, " "), tree, err, out)
	}
	return nil
}

func commit(tree, message string) error {
	if err := git(tree, "add", "-A", "-f"); err != nil {
		return err
	}
	return git(tree, "commit", "-q", "--allow-empty", "--no-verify", "-m", message)
}

// newRepository makes the copied tree a repository whose first commit is the base version.
func newRepository(tree string) error {
	if err := git(tree, "init", "-q"); err != nil {
		return err
	}
	if err := commit(tree, "base"); err != nil {
		return err
	}
	return git(tree, "tag", baseTag)
}

// backToBase moves the repository back. The files are undone separately.
func backToBase(tree string) error { return git(tree, "reset", "-q", "--mixed", baseTag) }
