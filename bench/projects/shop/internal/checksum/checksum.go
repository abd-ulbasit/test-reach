// Package checksum has its one sum written in assembly.
package checksum

import (
	"fmt"
	"net/http"
	"strconv"

	"example.com/shop/internal/web"
)

func add(a, b int) int

// Register adds the checksum routes.
func Register(mux *http.ServeMux) {
	web.Serve(mux, "/checksum", checksum)
	web.Serve(mux, "/parcel", parcel)
}

func number(r *http.Request) int {
	n, _ := strconv.Atoi(r.URL.Query().Get("n"))
	return n
}

func checksum(r *http.Request) (any, error) {
	n := number(r)
	total := 0
	for n > 0 {
		total = add(total, n%10)
		n /= 10
	}
	return fmt.Sprintf("sum=%d", total), nil
}

func parcel(r *http.Request) (any, error) {
	return fmt.Sprintf("PX-%d", add(number(r), 1000)), nil
}
