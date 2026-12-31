// Package web is the small HTTP layer every handler uses.
package web

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

// Handler answers one request. A string is sent as text, anything else as JSON.
type Handler func(r *http.Request) (any, error)

// Serve adds a handler to the mux.
func Serve(mux *http.ServeMux, path string, h Handler) {
	mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
		v, err := h(r)
		write(w, v, err)
	})
}

func write(w http.ResponseWriter, v any, err error) {
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		fmt.Fprintln(w, "error:", err)
		return
	}
	if s, ok := v.(string); ok {
		io.WriteString(w, s)
		return
	}
	json.NewEncoder(w).Encode(v)
}
