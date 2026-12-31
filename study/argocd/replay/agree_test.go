package main

import (
	"bytes"
	"testing"

	"testreach/internal/record"
)

func recorded(run string, start, test record.Proc) []*record.Record {
	programs := map[string]record.Program{"p": {Main: "m"}}
	start.Program, test.Program = "p", "p"
	return []*record.Record{
		{Setup: true, Run: run, Programs: programs, Procs: []record.Proc{start}},
		{Name: "T", Seq: 1, Run: run, Programs: programs, Procs: []record.Proc{test}},
	}
}

func TestAgree(t *testing.T) {
	a := recorded("1", record.Proc{Hit: []string{"start", "f"}}, record.Proc{Hit: []string{"f", "g"}, Live: []string{"loop"},
		Files: []record.File{{Op: record.Open, Path: "/x"}, {Op: record.Open, Path: "/tmp/1", Made: true}, {Op: record.Write, Path: "/log"}}})
	b := recorded("2", record.Proc{Hit: []string{"start", "loop"}}, record.Proc{Hit: []string{"f", "h", "i"},
		Files: []record.File{{Op: record.Open, Path: "/x"}}, Env: []record.EnvRead{{Name: "HOME"}}, Conns: []record.Conn{{Addr: "a:1"}, {Addr: "b:2", Recorded: true}}})
	b = append(b, &record.Record{Name: "Once", Run: "3"})
	var tests, things bytes.Buffer
	if err := agree(a, b, &tests, &things); err != nil {
		t.Fatal(err)
	}
	want := "test\tkind\tboth\tonly_a\tonly_b\nT\tfunction\t3\t1\t2\nT\tfile\t1\t0\t0\nT\tvariable\t0\t0\t1\nT\tserver\t0\t0\t1\n"
	if tests.String() != want {
		t.Errorf("got\n%s\nwant\n%s", tests.String(), want)
	}
	want = "tests\tkind\twhat\n1\tfunction\tm g\n1\tfunction\tm h\n1\tfunction\tm i\n1\tserver\ta:1\n1\tvariable\tHOME\n"
	if things.String() != want {
		t.Errorf("got\n%s\nwant\n%s", things.String(), want)
	}
}
