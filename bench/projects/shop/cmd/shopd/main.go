// Command shopd is the shop server.
package main

import (
	"log"
	"net"
	"net/http"
	"os"
	"strings"

	_ "example.com/shop/internal/boot/alpha"
	_ "example.com/shop/internal/boot/beta"

	"example.com/shop/internal/audit"
	"example.com/shop/internal/boot/registry"
	"example.com/shop/internal/catalog"
	"example.com/shop/internal/checksum"
	"example.com/shop/internal/diag"
	"example.com/shop/internal/guest"
	"example.com/shop/internal/imports"
	"example.com/shop/internal/info"
	"example.com/shop/internal/jobs"
	"example.com/shop/internal/kept"
	"example.com/shop/internal/ops"
	"example.com/shop/internal/pages"
	"example.com/shop/internal/pay"
	"example.com/shop/internal/pricing"
	"example.com/shop/internal/report"
	"example.com/shop/internal/shape"
	"example.com/shop/internal/ship"
	"example.com/shop/internal/theme"
	"example.com/shop/internal/web"
)

// version is set with -ldflags -X.
var version = "dev"

func main() {
	log.SetFlags(log.Lshortfile)
	mux := http.NewServeMux()
	for _, register := range []func(*http.ServeMux){
		registry.Register, catalog.Register, checksum.Register, imports.Register,
		jobs.Register, ops.Register, pages.Register, pay.Register, pricing.Register,
		report.Register, ship.Register, theme.Register, info.Register,
		audit.Register, guest.Register, kept.Register, shape.Register,
	} {
		register(mux)
	}
	diag.Register(mux, version)
	web.Serve(mux, "/motto", motto(readConfig()))
	serve(mux)
}

// readConfig runs once, before any test.
func readConfig() string {
	b, err := os.ReadFile("config/server.conf")
	if err != nil {
		log.Fatal(err)
	}
	_, value, _ := strings.Cut(strings.TrimSpace(string(b)), "=")
	return value
}

func motto(text string) web.Handler {
	return func(*http.Request) (any, error) { return text, nil }
}

// serve listens on a free port and writes the address where the test runner looks.
func serve(mux *http.ServeMux) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		log.Fatal(err)
	}
	file := os.Getenv("SHOP_ADDRFILE")
	if err := os.WriteFile(file+".tmp", []byte(l.Addr().String()), 0o644); err != nil {
		log.Fatal(err)
	}
	if err := os.Rename(file+".tmp", file); err != nil {
		log.Fatal(err)
	}
	log.Fatal(http.Serve(l, mux))
}
