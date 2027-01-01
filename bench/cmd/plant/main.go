// Command plant is the planted-bug study on Argo CD. It makes a list of changes, judges a part
// of the list by really running the tests, and adds the parts up.
//
//	plant list  -root DIR -recs DIR -reach FILE -out DIR     makes the list, after self checks
//	plant judge -root DIR -recs DIR -reach FILE -list DIR -part 2/10 -out DIR
//	plant merge -list DIR -out DIR PARTDIR...
//
// list and judge run only on a throwaway Linux runner set up by study/argocd/run.
package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"testreach/bench/internal/argo"
)

func main() {
	commands := map[string]func([]string) error{"list": list, "judge": judge, "merge": merge}
	if len(os.Args) < 2 || commands[os.Args[1]] == nil {
		fmt.Fprintln(os.Stderr, "usage: plant list|judge|merge ...")
		os.Exit(2)
	}
	if err := commands[os.Args[1]](os.Args[2:]); err != nil {
		fmt.Fprintln(os.Stderr, "plant:", err)
		os.Exit(1)
	}
}

// machineFlags are what list and judge share.
func machineFlags(f *flag.FlagSet) (*argo.Config, *string, *string) {
	c := &argo.Config{}
	f.StringVar(&c.Root, "root", "/opt/reach-study", "folder with argo-cd, gomod and work")
	f.StringVar(&c.Repo, "repo", ".", "checkout of this repository")
	f.StringVar(&c.Reach, "reach", "", "the reach program")
	f.StringVar(&c.Out, "out", "", "folder for results and logs")
	recs := f.String("recs", "", "folder with one folder of recordings per order")
	orders := f.String("orders", "same 7", "the order that decides and the other one")
	return c, recs, orders
}

func open(c *argo.Config, recs, orders string) (*argo.Machine, error) {
	names := strings.Fields(orders)
	if len(names) != 2 || c.Reach == "" || c.Out == "" || recs == "" {
		return nil, errors.New("-reach, -out, -recs and two -orders are needed")
	}
	var err error
	for _, p := range []*string{&c.Root, &c.Repo, &c.Reach, &c.Out, &recs} {
		if *p, err = filepath.Abs(*p); err != nil {
			return nil, err
		}
	}
	for i, n := range names {
		c.Recs[i] = filepath.Join(recs, n)
	}
	return argo.New(*c)
}

// tests are the names in study/argocd/run/slice-list.tsv, in its order.
func tests(repo string) ([]string, error) {
	f, err := os.Open(filepath.Join(repo, "study", "argocd", "run", "slice-list.tsv"))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []string
	for s := bufio.NewScanner(f); s.Scan(); {
		if _, name, ok := strings.Cut(s.Text(), "\t"); ok {
			out = append(out, name)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no tests in %s", f.Name())
	}
	return out, nil
}
