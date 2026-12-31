package main

import (
	"bufio"
	"cmp"
	"fmt"
	"io"
	"maps"
	"slices"

	"testreach/internal/record"
)

// item is one thing a test used: a function, a file, a variable or an unrecorded server.
type item struct{ kind, what string }

// used gathers what each test used, the start of its servers included. Every recording has fresh
// servers, so nothing else can count for a test. What a recorded process made itself is left out:
// it follows from the rest, and its name is often random.
func used(recs []*record.Record) map[string]map[item]bool {
	setup := map[string][]*record.Record{}
	for _, r := range recs {
		if r.Setup {
			setup[r.Run] = append(setup[r.Run], r)
		}
	}
	out := map[string]map[item]bool{}
	for _, r := range recs {
		if r.Setup || r.Name == "" {
			continue
		}
		if out[r.Name] == nil {
			out[r.Name] = map[item]bool{}
		}
		for _, one := range append([]*record.Record{r}, setup[r.Run]...) {
			items(one, out[r.Name])
		}
	}
	return out
}

func items(r *record.Record, set map[item]bool) {
	for i := range r.Procs {
		p := &r.Procs[i]
		main := r.Programs[p.Program].Main
		for _, l := range [][]string{p.Hit, p.Live} {
			for _, f := range l {
				set[item{"function", main + " " + f}] = true
			}
		}
		for _, f := range p.Files {
			if f.Op != record.Write && !f.Made {
				set[item{"file", string(f.Op) + " " + f.Path}] = true
			}
		}
		for _, e := range p.Env {
			set[item{"variable", e.Name}] = true
		}
		for _, c := range p.Conns {
			if !c.Recorded {
				set[item{"server", c.Addr}] = true
			}
		}
	}
}

// runsOf gives for each test all records of the runs it was recorded in, the start of its servers
// included.
func runsOf(recs []*record.Record) map[string][]*record.Record {
	byRun := map[string][]*record.Record{}
	for _, r := range recs {
		byRun[r.Run] = append(byRun[r.Run], r)
	}
	out := map[string][]*record.Record{}
	for _, r := range recs {
		if !r.Setup && r.Name != "" {
			out[r.Name] = append(out[r.Name], byRun[r.Run]...)
		}
	}
	return out
}

// agree writes how far two recordings of the same tests agree: for each test and kind how many
// things both saw and how many only one of them, and for each thing in how many tests that was so.
//
// It gathers one test at a time: all tests of Argo CD together do not fit into a small machine.
func agree(a, b []*record.Record, perTest, perItem io.Writer) error {
	runsA, runsB := runsOf(a), runsOf(b)
	alone := map[item]int{}
	w := bufio.NewWriter(perTest)
	fmt.Fprintln(w, "test\tkind\tboth\tonly_a\tonly_b")
	for _, t := range slices.Sorted(maps.Keys(runsA)) {
		if runsB[t] == nil {
			continue // recorded once only: the rule runs it, there is nothing to hold against it
		}
		x, y := used(runsA[t])[t], used(runsB[t])[t]
		for _, kind := range []string{"function", "file", "variable", "server"} {
			var both, onlyA, onlyB int
			for i := range x {
				switch {
				case i.kind != kind:
				case y[i]:
					both++
				default:
					onlyA++
					alone[i]++
				}
			}
			for i := range y {
				if i.kind == kind && !x[i] {
					onlyB++
					alone[i]++
				}
			}
			fmt.Fprintf(w, "%s\t%s\t%d\t%d\t%d\n", t, kind, both, onlyA, onlyB)
		}
	}
	if err := w.Flush(); err != nil {
		return err
	}
	list := slices.SortedFunc(maps.Keys(alone), func(i, j item) int {
		return cmp.Or(cmp.Compare(alone[j], alone[i]), cmp.Compare(i.kind, j.kind), cmp.Compare(i.what, j.what))
	})
	w = bufio.NewWriter(perItem)
	fmt.Fprintln(w, "tests\tkind\twhat")
	for _, i := range list {
		fmt.Fprintf(w, "%d\t%s\t%s\n", alone[i], i.kind, i.what)
	}
	return w.Flush()
}
