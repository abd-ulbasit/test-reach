package plant

import (
	"slices"
	"strings"

	"testreach/bench/internal/reach"
)

// Partial keeps what at least one test used and not every test did: a bug that every test
// reaches can not show a wrong skip. Data files are kept only from test data folders.
func Partial(each []reach.Usage) reach.Usage {
	some := func(get func(reach.Usage) []string) (out []string) {
		n := map[string]int{}
		for _, u := range each {
			for _, x := range get(u) {
				n[x]++
			}
		}
		for x, k := range n {
			if k < len(each) {
				out = append(out, x)
			}
		}
		slices.Sort(out)
		return out
	}
	data := func(paths []string) []string {
		return slices.DeleteFunc(paths, func(p string) bool { return !strings.Contains(p, "/testdata/") })
	}
	return reach.Usage{
		Funcs:   some(func(u reach.Usage) []string { return u.Funcs }),
		Files:   data(some(func(u reach.Usage) []string { return u.Files })),
		Linked:  data(some(func(u reach.Usage) []string { return u.Linked })),
		Missing: data(some(func(u reach.Usage) []string { return u.Missing })),
	}
}
