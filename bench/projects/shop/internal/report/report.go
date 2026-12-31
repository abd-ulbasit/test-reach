// Package report runs a child shell script.
package report

import (
	"net/http"
	"os/exec"

	"example.com/shop/internal/web"
)

// Register adds the report routes.
func Register(mux *http.ServeMux) {
	web.Serve(mux, "/report", full)
	web.Serve(mux, "/report/title", title)
}

// run starts the script itself, so its executable bit matters.
func run(total string) (string, error) {
	out, err := exec.Command("./scripts/report.sh", total).Output()
	return string(out), err
}

func full(r *http.Request) (any, error) { return run(r.URL.Query().Get("total")) }

func title(*http.Request) (any, error) {
	out, err := run("0")
	if err != nil {
		return nil, err
	}
	for i, c := range out {
		if c == '\n' {
			return "title=" + out[:i], nil
		}
	}
	return out, nil
}
