// Package pricing holds the package variables whose values matter.
package pricing

import (
	"cmp"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"

	"example.com/shop/internal/web"
	"example.com/shoplib/money"
	"example.com/shoplib/rates"
)

var standardFee = 500

var expressFee = 900

var chartSuffix = ".chart"

var provSuffix = ".prov"

var couriers = []string{"ada", "bo", "cy"}

var orders = []int{300, 1200, 800}

const weightLimit = 30

// zones is filled by code that runs at start-up.
var zones = buildZones()

func buildZones() map[string]string {
	return map[string]string{"eu": "near", "us": "far", "uk": "near"}
}

// Register adds the price routes.
func Register(mux *http.ServeMux) {
	web.Serve(mux, "/fee/standard", standard)
	web.Serve(mux, "/fee/express", express)
	web.Serve(mux, "/cache/names", cacheNames)
	web.Serve(mux, "/couriers", listCouriers)
	web.Serve(mux, "/discount", discount)
	web.Serve(mux, "/money", format)
	web.Serve(mux, "/tax", tax)
	web.Serve(mux, "/largest", largest)
	web.Serve(mux, "/weight", weight)
	web.Serve(mux, "/zone", zone)
	web.Serve(mux, "/region", region)
	web.Serve(mux, "/greeting", greeting)
	registerPromo(mux)
}

func standard(*http.Request) (any, error) { return fmt.Sprintf("fee=%d", standardFee), nil }

func express(*http.Request) (any, error) { return fmt.Sprintf("fee=%d", expressFee), nil }

func cacheNames(r *http.Request) (any, error) {
	name := r.URL.Query().Get("name")
	return name + chartSuffix + " " + name + provSuffix, nil
}

func listCouriers(*http.Request) (any, error) { return strings.Join(couriers, ","), nil }

func amount(r *http.Request) int {
	n, _ := strconv.Atoi(r.URL.Query().Get("cents"))
	return n
}

func discount(r *http.Request) (any, error) {
	return fmt.Sprintf("pay=%d", money.Discount(amount(r))), nil
}

func format(r *http.Request) (any, error) {
	return money.Format(amount(r), os.Getenv("SHOP_CURRENCY")), nil
}

func tax(r *http.Request) (any, error) {
	return fmt.Sprintf("tax=%d", rates.Of(r.URL.Query().Get("region"))), nil
}

// top is the largest value of a slice that is not empty.
func top[T cmp.Ordered](values []T) T {
	best := values[0]
	for _, v := range values[1:] {
		best = max(best, v)
	}
	return best
}

func largest(*http.Request) (any, error) { return fmt.Sprintf("largest=%d", top(orders)), nil }

func weight(r *http.Request) (any, error) {
	kg, _ := strconv.Atoi(r.URL.Query().Get("kg"))
	return fmt.Sprintf("ok=%t", kg <= weightLimit), nil
}

func zone(r *http.Request) (any, error) { return zones[r.URL.Query().Get("region")], nil }

func region(*http.Request) (any, error) { return "region=" + os.Getenv("SHOP_REGION"), nil }

func greeting(*http.Request) (any, error) {
	if os.Getenv("SHOP_REGION") == "us" {
		return "howdy", nil
	}
	return "hello", nil
}
