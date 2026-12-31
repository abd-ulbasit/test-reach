// Package catalog reads the products folder. Every file in it is a product.
package catalog

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"example.com/shop/internal/web"
)

// Product is one file of data/products.
type Product struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Price int    `json:"price_cents"`
	Stock int    `json:"stock"`
}

// reserved is stock that is already sold.
var reserved = map[string]int{"apple": 2, "pear": 1}

const dir = "data/products"

func load() ([]Product, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var all []Product
	for _, e := range entries {
		p, err := read(filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, err
		}
		all = append(all, p)
	}
	return all, nil
}

func read(path string) (Product, error) {
	var p Product
	b, err := os.ReadFile(path)
	if err != nil {
		return p, err
	}
	if err := json.Unmarshal(b, &p); err != nil {
		return p, fmt.Errorf("%s: %w", path, err)
	}
	return p, nil
}

// Register adds the product routes.
func Register(mux *http.ServeMux) {
	web.Serve(mux, "/products", list)
	web.Serve(mux, "/products/count", count)
	web.Serve(mux, "/products/item", item)
	web.Serve(mux, "/products/search", search)
	web.Serve(mux, "/stock", stock)
}

func list(*http.Request) (any, error) {
	all, err := load()
	var names []string
	for _, p := range all {
		names = append(names, p.Name)
	}
	return strings.Join(names, ","), err
}

// sum adds any kind of whole number.
func sum[T ~int | ~int64](values []T) (total T) {
	for _, v := range values {
		total += v
	}
	return total
}

func count(*http.Request) (any, error) {
	all, err := load()
	var stocks []int
	for _, p := range all {
		stocks = append(stocks, p.Stock)
	}
	return fmt.Sprintf("kinds=%d units=%d", len(all), sum(stocks)), err
}

func item(r *http.Request) (any, error) {
	return read(filepath.Join(dir, filepath.Base(r.URL.Query().Get("id"))+".json"))
}

func search(r *http.Request) (any, error) {
	all, err := load()
	var found []string
	for _, p := range all {
		if strings.HasPrefix(p.ID, r.URL.Query().Get("q")) {
			found = append(found, p.ID)
		}
	}
	return strings.Join(found, " "), err
}

func stock(r *http.Request) (any, error) {
	p, err := read(filepath.Join(dir, filepath.Base(r.URL.Query().Get("id"))+".json"))
	return fmt.Sprintf("free=%d", p.Stock-reserved[p.ID]), err
}
