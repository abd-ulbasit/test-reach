package plant

import (
	"slices"
	"strings"

	"testreach/bench/internal/change"
	"testreach/bench/internal/gen"
)

// classify says where a change sits. Paths start with the folder under the study's root: the
// Argo CD checkout or the module cache. gitops-engine lives in the checkout but is a library.
func classify(c change.Change) (library, startup, testCode bool) {
	for _, e := range c.Edits {
		library = library || strings.HasPrefix(e.Path, "gomod/") || strings.HasPrefix(e.Path, "argo-cd/gitops-engine/")
		testCode = testCode || strings.HasPrefix(e.Path, "argo-cd/test/") || strings.HasSuffix(e.Path, "_test.go")
	}
	startup = slices.Contains(gen.Groups["start-up code"], c.Kind)
	return library, startup, testCode
}
