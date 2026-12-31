// Package diag answers questions about the running program.
package diag

import (
	"debug/elf"
	"fmt"
	"net/http"
	"os"
	"runtime/debug"

	"example.com/shop/internal/web"
)

// version is set by the server from its -X value.
var version = "dev"

// Register adds the diagnostic routes.
func Register(mux *http.ServeMux, v string) {
	version = v
	web.Serve(mux, "/origin", origin)
	web.Serve(mux, "/version", showVersion)
	web.Serve(mux, "/version/module", module)
	web.Serve(mux, "/version/flags", flags)
	web.Serve(mux, "/version/symbols", symbols)
}

func showVersion(*http.Request) (any, error) { return "version=" + version, nil }

func module(*http.Request) (any, error) {
	info, _ := debug.ReadBuildInfo()
	for _, d := range info.Deps {
		if d.Path == "example.com/shoplib" {
			return "shoplib=" + d.Version, nil
		}
	}
	return "shoplib=?", nil
}

// symbols says whether this program can still name its own functions from its file.
func symbols(*http.Request) (any, error) {
	path, err := os.Executable()
	if err != nil {
		return nil, err
	}
	f, err := elf.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	all, err := f.Symbols()
	return fmt.Sprintf("symbols=%t", err == nil && len(all) > 0), nil
}

func flags(*http.Request) (any, error) {
	info, _ := debug.ReadBuildInfo()
	out := "flags:"
	for _, s := range info.Settings {
		if s.Key == "-tags" {
			out += " " + s.Key + "=" + s.Value
		}
	}
	return out, nil
}
