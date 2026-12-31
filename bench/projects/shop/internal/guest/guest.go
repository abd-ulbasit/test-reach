// Package guest keeps something in the memory of the server that a later test can see.
package guest

import (
	"net/http"
	"sync"

	"example.com/shop/internal/web"
)

var (
	mu    sync.Mutex
	names []string
	word  = "welcome"
)

// Register adds the guest book.
func Register(mux *http.ServeMux) {
	web.Serve(mux, "/guest/sign", sign)
	web.Serve(mux, "/guest/greet", greet)
}

func sign(r *http.Request) (any, error) {
	mu.Lock()
	defer mu.Unlock()
	names = append(names, r.URL.Query().Get("name"))
	return "signed", nil
}

func greet(*http.Request) (any, error) {
	mu.Lock()
	defer mu.Unlock()
	return word, nil
}
