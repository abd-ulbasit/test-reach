// Package kept holds what the server loads once and keeps: a value, a cached type, an open
// file and an open folder. A later test uses them without loading them itself.
package kept

import (
	"io"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"

	"example.com/shop/internal/web"
)

var title = sync.OnceValue(loadTitle)

func loadTitle() string { return strings.ToUpper("corner shop") }

// Badge is first encoded by an early test; encoding/json remembers its fields.
type Badge struct {
	Who string `json:"who"`
}

var notesFolder = sync.OnceValues(func() (*os.File, error) { return os.Open("data/notes") })

// Register adds the routes and opens the notice for the life of the server.
func Register(mux *http.ServeMux) {
	notice, err := os.Open("config/notice.txt")
	web.Serve(mux, "/kept/title", func(*http.Request) (any, error) { return title(), nil })
	web.Serve(mux, "/kept/badge", func(r *http.Request) (any, error) {
		return Badge{Who: r.URL.Query().Get("who")}, nil
	})
	web.Serve(mux, "/kept/notice", func(*http.Request) (any, error) {
		if err != nil {
			return nil, err
		}
		b, err := io.ReadAll(io.NewSectionReader(notice, 0, 1<<20))
		return string(b), err
	})
	web.Serve(mux, "/kept/notes", notes)
}

// notes lists the folder through the handle that the first caller opened.
func notes(*http.Request) (any, error) {
	dir, err := notesFolder()
	if err != nil {
		return nil, err
	}
	if _, err := dir.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	names, err := dir.Readdirnames(-1)
	slices.Sort(names)
	return strings.Join(names, " "), err
}
