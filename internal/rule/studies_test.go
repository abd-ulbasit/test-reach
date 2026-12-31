package rule

import (
	"os"
	"testing"

	"testreach/internal/record"
)

// argo gives a world with the settings of the Argo CD study in place of its own exceptions.
func argo(t *testing.T) *world {
	t.Helper()
	f, err := os.Open("../../study/argocd/settings.json")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	c, err := ReadConfig(f)
	if err != nil {
		t.Fatal(err)
	}
	w := newWorld()
	w.cfg.Servers, w.cfg.Ignore = c.Servers, c.Ignore
	for _, v := range []map[string]string{w.old.Build, w.new.Build} {
		v["machine"], v["k3s"] = "m", "k"
	}
	return w
}

// An exception that covers more than its reason speaks of is a wrong skip that nobody notices. These
// are the uses that the recordings hold (study/argocd/who.py), and neighbours that must still count.
func TestExceptionsOfTheArgoCDStudy(t *testing.T) {
	at := func(op record.Op, rel string, missing bool) record.File {
		return record.File{Op: op, Path: file(rel), Real: file(rel), Missing: missing}
	}
	for _, c := range []struct {
		use  any
		runs bool
	}{
		{at(record.Stat, ".git", false), false},
		{at(record.Open, ".git/HEAD", false), false},
		{at(record.Stat, ".git/commondir", true), false},
		{at(record.Stat, ".git/objects", false), false},
		{at(record.Stat, ".git/refs", false), false},
		{at(record.Open, ".git/config", false), true},
		{at(record.Open, ".git/refs/heads/x", false), true},
		{at(record.Stat, ".git/shallow", true), true},
		{at(record.List, "dist", false), false},
		{at(record.Open, "dist/other", false), true},
		{"127.0.0.1:2222", false}, {"0.0.0.0:2222", false}, {"[::1]:2222", false}, {"[::]:2222", false},
		{"203.0.113.7:2222", true}, {"[2001:db8::1]:2222", true},
		{"127.0.0.1:53", false}, {"[::1]:53", false}, {"127.0.0.53:53", false}, {"203.0.113.7:53", true},
		{"127.0.0.1:6443", false}, {"203.0.113.7:6443", true},
	} {
		w := argo(t)
		if f, ok := c.use.(record.File); ok {
			w.reads(f)
		} else {
			for _, p := range w.procs() {
				p.Conns = []record.Conn{{Addr: c.use.(string)}}
			}
		}
		if p := w.decide(t); p.Tests[0].Run != c.runs {
			t.Errorf("%v: run %v, want %v: %v", c.use, p.Tests[0].Run, c.runs, p.Tests[0].Reasons)
		}
	}
}
