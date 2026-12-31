// Package pay asks a payment service that nobody records.
package pay

import (
	"io"
	"net/http"
	"net/url"
	"os"

	"example.com/shop/internal/web"
)

// Register adds the payment route.
func Register(mux *http.ServeMux) {
	web.Serve(mux, "/pay", pay)
	web.Serve(mux, "/sign", sign)
}

func pay(r *http.Request) (any, error) {
	addr := os.Getenv("PAY_ADDR")
	resp, err := http.Get("http://" + addr + "/charge?cents=" + url.QueryEscape(r.URL.Query().Get("cents")))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	return string(b), err
}

// sign shows the text that was prepared outside, before the shop started.
func sign(*http.Request) (any, error) {
	b, err := os.ReadFile(os.Getenv("PAY_SIGN"))
	return string(b), err
}
