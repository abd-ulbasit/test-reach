// Package pages serves templates from a folder and texts embedded in the program.
package pages

import (
	"embed"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"text/template"

	"example.com/shop/internal/web"
	"example.com/shoplib/money"
)

//go:embed assets/banner.txt
var banner string

//go:embed assets/help/*.txt
var help embed.FS

// Register adds the page routes.
func Register(mux *http.ServeMux) {
	web.Serve(mux, "/page", page)
	web.Serve(mux, "/banner", showBanner)
	web.Serve(mux, "/banner/width", bannerWidth)
	web.Serve(mux, "/help", helpText)
}

// page renders one template; without a name it lists them all.
func page(r *http.Request) (any, error) {
	t, err := template.ParseGlob("templates/*.tmpl")
	if err != nil {
		return nil, err
	}
	name := r.URL.Query().Get("name")
	if name == "" {
		return index()
	}
	log.Printf("page %s", name)
	var out strings.Builder
	data := map[string]string{"Item": "apple", "Total": money.Format(120, os.Getenv("SHOP_CURRENCY"))}
	err = t.ExecuteTemplate(&out, name+".tmpl", data)
	return out.String(), err
}

func index() (string, error) {
	files, err := filepath.Glob("templates/*.tmpl")
	var names []string
	for _, f := range files {
		names = append(names, strings.TrimSuffix(filepath.Base(f), ".tmpl"))
	}
	return strings.Join(names, " "), err
}

func showBanner(*http.Request) (any, error) { return banner, nil }

func bannerWidth(*http.Request) (any, error) {
	return fmt.Sprintf("width=%d", len(strings.TrimSpace(banner))), nil
}

func helpText(r *http.Request) (any, error) {
	if topic := r.URL.Query().Get("topic"); topic != "" {
		b, err := help.ReadFile("assets/help/" + topic + ".txt")
		return string(b), err
	}
	entries, err := help.ReadDir("assets/help")
	var names []string
	for _, e := range entries {
		names = append(names, strings.TrimSuffix(e.Name(), ".txt"))
	}
	return strings.Join(names, " "), err
}
