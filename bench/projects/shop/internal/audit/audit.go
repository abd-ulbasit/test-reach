// Package audit records which function caused an entry, by asking the runtime.
package audit

import (
	"net/http"
	"path"
	"runtime"

	"example.com/shop/internal/web"
)

var last string

//go:noinline
func emit() {
	pc, _, _, _ := runtime.Caller(2)
	last = path.Base(runtime.FuncForPC(pc).Name())
}

// Note writes an entry on behalf of its caller.
//
//go:noinline
func Note() { emit() }

//go:noinline
func viewed() { Note() }

// Register adds the audit route.
func Register(mux *http.ServeMux) {
	web.Serve(mux, "/audit", func(*http.Request) (any, error) {
		viewed()
		return "by " + last, nil
	})
}
