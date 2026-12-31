// Package registry answers in what order start-up code ran.
package registry

import (
	"net/http"
	"strings"

	"example.com/shop/internal/web"
	"example.com/shoplib/stages"
)

var steps []string

// Step records one step of this server's start.
func Step(name string) { steps = append(steps, name) }

// Register adds the start-up routes.
func Register(mux *http.ServeMux) {
	web.Serve(mux, "/pipeline", pipeline)
	web.Serve(mux, "/pipeline/first", first)
	web.Serve(mux, "/pipeline/steps", listSteps)
}

func pipeline(*http.Request) (any, error) { return strings.Join(stages.All(), " "), nil }

func first(*http.Request) (any, error) { return "first=" + stages.All()[0], nil }

func listSteps(*http.Request) (any, error) { return strings.Join(steps, " "), nil }
