//go:build promo

package pricing

import (
	"net/http"

	"example.com/shop/internal/web"
)

func registerPromo(mux *http.ServeMux) {
	web.Serve(mux, "/promo", func(*http.Request) (any, error) { return "half price today", nil })
}
