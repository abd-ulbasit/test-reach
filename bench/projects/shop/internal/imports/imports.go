// Package imports reads a catalogue from any folder, also one reached through a link.
package imports

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"example.com/shop/internal/web"
)

// Register adds the import route.
func Register(mux *http.ServeMux) {
	web.Serve(mux, "/import", load)
}

func load(r *http.Request) (any, error) {
	dir := r.URL.Query().Get("dir")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var items []string
	for _, e := range entries {
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, err
		}
		items = append(items, strings.Fields(string(b))...)
	}
	return strings.Join(items, " "), nil
}
