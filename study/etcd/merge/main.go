// Merge puts two snapshots of one version of etcd into one.
//
// etcd's servers and tools are built without build tags and its test programs with -tags=e2e, and
// "reach snap" takes one set of tags for all programs. The tags are written into each program, so a
// snapshot that described the servers with the test tags would describe other programs than the
// recorded ones. So study/etcd/snapshots.sh describes them in two calls, and this joins the two.
// If it joined snapshots of different trees or machines, a difference between them would be
// compared with the wrong version and could go unnoticed, so anything that differs is an error.
package main

import (
	"errors"
	"flag"
	"fmt"
	"maps"
	"os"
	"reflect"
	"slices"

	"testreach/internal/snap"
)

func main() {
	out := flag.String("o", "", "file to write")
	flag.Parse()
	if err := run(*out, flag.Args()); err != nil {
		fmt.Fprintln(os.Stderr, "merge:", err)
		os.Exit(1)
	}
}

func run(out string, in []string) error {
	if out == "" || len(in) != 2 {
		return errors.New("usage: merge -o OUT PLAIN.snap TAGGED.snap")
	}
	plain, err := snap.Load(in[0])
	if err != nil {
		return err
	}
	tagged, err := snap.Load(in[1])
	if err != nil {
		return err
	}
	both, err := merge(plain, tagged)
	if err != nil {
		return err
	}
	return both.Save(out)
}

// merge joins the programs of two snapshots that agree in everything else but the build tags.
func merge(plain, tagged *snap.Snapshot) (*snap.Snapshot, error) {
	a, b := *plain, *tagged
	a.Build, b.Build = maps.Clone(a.Build), maps.Clone(b.Build)
	tags := fmt.Sprintf("%q for %v, %q for %v", a.Build["tags"], slices.Sorted(maps.Keys(a.Programs)), b.Build["tags"], slices.Sorted(maps.Keys(b.Programs)))
	delete(a.Build, "tags")
	delete(b.Build, "tags")
	a.Programs, b.Programs, a.Compiled, b.Compiled = nil, nil, nil, nil
	av, bv := reflect.ValueOf(a), reflect.ValueOf(b)
	for i := range av.NumField() {
		if !reflect.DeepEqual(av.Field(i).Interface(), bv.Field(i).Interface()) {
			return nil, fmt.Errorf("the two snapshots differ in %s", av.Type().Field(i).Name)
		}
	}
	out := *plain
	out.Build = a.Build
	out.Build["tags"] = tags
	out.Programs, out.Compiled = maps.Clone(plain.Programs), maps.Clone(plain.Compiled)
	for main, p := range tagged.Programs {
		if out.Programs[main] != nil {
			return nil, fmt.Errorf("both snapshots have the program %s", main)
		}
		out.Programs[main], out.Compiled[main] = p, tagged.Compiled[main]
	}
	return &out, nil
}
