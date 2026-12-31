package snap

import (
	"os/exec"
	"testing"

	"testreach/internal/record"
)

// The rule holds this against what the recorder noted, so both must call one version the same, and
// must not call a changed tree by the name of its commit.
func TestCommitOfAChangedTree(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	for _, args := range [][]string{{"add", "-A"}, {"-c", "user.name=t", "-c", "user.email=t@t", "commit", "-qm", "b"}} {
		out, err := exec.Command("git", append([]string{"-C", p.dir}, args...)...).CombinedOutput()
		must(t, wrap(err, out))
	}
	clean := p.take(Options{}).Commit
	if len(clean) != 40 {
		t.Fatalf("commit of a clean tree: %q", clean)
	}
	p.edit(edit{"notes.txt", "", "new"})
	if got := p.take(Options{}).Commit; got != clean+record.Edited {
		t.Errorf("commit of a tree with a new file: %q, want %q", got, clean+record.Edited)
	}
}
