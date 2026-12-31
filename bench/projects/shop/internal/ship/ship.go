// Package ship picks behaviour by asking a value which methods it has.
package ship

import (
	"fmt"
	"net/http"

	"example.com/shop/internal/web"
)

// Shipper is every way to send a parcel.
type Shipper interface{ Cost() int }

// Insurer is found with a type assertion: not every shipper is one.
type Insurer interface{ Insurance() int }

// Post is the cheap way.
type Post struct{}

// Cost of sending by post.
func (Post) Cost() int { return 300 }

// Courier is the fast way, and it is insured.
type Courier struct{}

// Cost of sending by courier.
func (Courier) Cost() int { return 700 }

// Insurance of a courier parcel.
func (Courier) Insurance() int { return 50 }

var byName = map[string]Shipper{"post": Post{}, "courier": Courier{}}

// Register adds the shipping route.
func Register(mux *http.ServeMux) {
	web.Serve(mux, "/ship", quote)
}

func quote(r *http.Request) (any, error) {
	s, ok := byName[r.URL.Query().Get("by")]
	if !ok {
		return nil, fmt.Errorf("no such way to ship")
	}
	total := s.Cost()
	insured := false
	if i, ok := s.(Insurer); ok {
		total += i.Insurance()
		insured = true
	}
	return fmt.Sprintf("total=%d insured=%t", total, insured), nil
}
