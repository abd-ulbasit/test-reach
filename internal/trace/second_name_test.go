//go:build linux

package trace_test

import (
	"os"
	"strings"
	"testing"

	"testreach/internal/record"
)

// A file can be read by a name that it got during the run. The new name does not say where the
// content came from, so the old one must be in the record as opened, with its content.
func TestFileWithASecondName(t *testing.T) {
	for _, c := range []struct{ name, script string }{
		{"a hard link", "ln OLD NEW && cat NEW"},
		{"a rename", "mv OLD NEW && cat NEW"},
		{"a hard link that somebody else reads later", "ln OLD NEW; sh -c 'cat NEW'"},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := watchGap(t)
			p := r.input()
			r.record([]string{"-name", "n"}, "/bin/sh", "-c", strings.NewReplacer("OLD", p, "NEW", r.dir+"/second").Replace(c.script)+" > /dev/null")
			r.noWarnings()
			sum := ""
			for _, q := range r.named("n").Procs {
				for _, f := range q.Files {
					if f.Op == record.Open && f.Real == p {
						sum = f.SHA256
					}
				}
			}
			if sum == "" {
				t.Errorf("the content of %s was read by another name, and no entry says so: %+v", p, r.named("n").Procs)
			}
		})
	}
}

// Files that the run made itself follow from what their writer used, under any name.
func TestSecondNameOfAMadeFile(t *testing.T) {
	r := watchGap(t)
	d := r.dir
	r.record([]string{"-name", "n"}, "/bin/sh", "-c", "mkdir "+d+"/a && echo x > "+d+"/a/f && ln "+d+"/a/f "+d+"/g && mv "+d+"/a "+d+"/b && cat "+d+"/b/f "+d+"/g > /dev/null")
	r.noWarnings()
	for _, q := range r.named("n").Procs {
		for _, f := range q.Files {
			if f.Op == record.Open && strings.HasPrefix(f.Real, d) && !f.Made {
				t.Errorf("the run made this file: %+v", f)
			}
		}
	}
}

// A folder that was there before takes files along that nobody names.
func TestRenamedFolderFromBefore(t *testing.T) {
	r := watchGap(t)
	d := r.dir
	if err := os.MkdirAll(d+"/old", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(d+"/old/f", []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	r.record([]string{"-name", "n"}, "/bin/sh", "-c", "mv "+d+"/old "+d+"/new && cat "+d+"/new/f > /dev/null")
	if w := strings.Join(r.named("n").Warnings, "\n"); !strings.Contains(w, "a folder that was there before the run got another name") {
		t.Errorf("no warning about the files in it: %q", w)
	}
}
