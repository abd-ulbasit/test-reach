package walk

import (
	"os"
	"path/filepath"
	"testing"
)

// proc makes a folder that looks like /proc of process 5, with one link at name.
func proc(t *testing.T, name, target string) string {
	root := t.TempDir()
	p := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, p); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(root+"/real", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(root+"/real/f", nil, 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// A handle leads to what the process holds. It is followed, and it is not noted as a link.
func TestHandlesAreFollowedAndNotNoted(t *testing.T) {
	for name, target := range map[string]string{
		"/proc/5/fd/3": "/real/f", "/proc/5/exe": "/real/f", "/proc/5/cwd": "/real", "/proc/5/root": "/real",
		"/proc/5/task/6/fd/3": "/real/f", "/proc/5/task/6/cwd": "/real",
	} {
		ask, end := name, target
		if target == "/real" {
			ask, end = name+"/f", "/real/f"
		}
		r, err := Walk(proc(t, name, target), ask, "5", true)
		if err != nil || r.Real != end || r.Missing || len(r.Links) != 0 {
			t.Errorf("%s -> %s: %+v %v, want %s and no links", ask, target, r, err, end)
		}
	}
}

// Any other link in /proc is a link like every link.
func TestOtherLinksInProcAreNoted(t *testing.T) {
	r, err := Walk(proc(t, "/proc/mounts", "/real/f"), "/proc/mounts", "5", true)
	if err != nil || r.Real != "/real/f" || len(r.Links) != 1 {
		t.Errorf("%+v %v", r, err)
	}
}

func TestDeletedFileBehindAHandleIsMissing(t *testing.T) {
	r, err := Walk(proc(t, "/proc/5/fd/3", "/real/gone (deleted)"), "/proc/5/fd/3", "5", true)
	if err != nil || !r.Missing || r.Real != "/real/gone" {
		t.Errorf("%+v %v", r, err)
	}
}

func TestPipeBehindAHandleHasNoPath(t *testing.T) {
	r, err := Walk(proc(t, "/proc/5/fd/3", "pipe:[7]"), "/proc/5/fd/3", "5", true)
	if err != nil || r.Missing || r.Real != "/proc/5/fd/3" || len(r.Links) != 0 {
		t.Errorf("%+v %v", r, err)
	}
}

// "lnk/" means the folder that lnk leads to, also for a call that does not follow links.
func TestNameEndingWithASlashFollowsTheLastLink(t *testing.T) {
	d := setup(t)
	r, err := Walk("", d+"/rel/", "", false)
	if err != nil || r.Real != d+"/a" || len(r.Links) != 1 {
		t.Errorf("%+v %v", r, err)
	}
}
