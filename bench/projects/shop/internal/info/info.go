// Package info answers with small facts, each kept in its own package variable.
package info

import (
	"fmt"
	"net/http"
	"os"
	"strings"

	"example.com/shop/internal/web"
)

var (
	opening = 9
	closing = 17
	floors  = 3
	tills   = 4
	parking = 40
	lockers = 12
	shelves = 60
	carts   = 25
	aisles  = 8
	doors   = 2
)

var (
	shopName = "Corner"
	city     = "Springfield"
	phone    = "555-0100"
	mail     = "help@example.com"
	slogan   = "open late"
	manager  = "kim"
	street   = "Elm Road"
	country  = "Freedonia"
	motif    = "oak"
	greeter  = "sam"
)

// Register adds the fact routes.
func Register(mux *http.ServeMux) {
	web.Serve(mux, "/info/hours", hours)
	web.Serve(mux, "/info/building", building)
	web.Serve(mux, "/info/outside", outside)
	web.Serve(mux, "/info/address", address)
	web.Serve(mux, "/info/contact", contact)
	web.Serve(mux, "/info/staff", staff)
	web.Serve(mux, "/info/stockroom", stockroom)
	web.Serve(mux, "/info/entrance", entrance)
	web.Serve(mux, "/info/place", place)
	web.Serve(mux, "/info/style", style)
	web.Serve(mux, "/featured", featured)
	web.Serve(mux, "/motd", motd)
}

func hours(*http.Request) (any, error) { return fmt.Sprintf("%d-%d", opening, closing), nil }

func building(*http.Request) (any, error) {
	return fmt.Sprintf("floors=%d tills=%d", floors, tills), nil
}

func outside(*http.Request) (any, error) {
	return fmt.Sprintf("parking=%d lockers=%d", parking, lockers), nil
}

func address(*http.Request) (any, error) { return shopName + ", " + city, nil }

func contact(*http.Request) (any, error) { return phone + " " + mail, nil }

func staff(*http.Request) (any, error) { return manager + ": " + slogan, nil }

func stockroom(*http.Request) (any, error) {
	return fmt.Sprintf("shelves=%d carts=%d", shelves, carts), nil
}

func entrance(*http.Request) (any, error) {
	return fmt.Sprintf("aisles=%d doors=%d", aisles, doors), nil
}

func place(*http.Request) (any, error) { return street + ", " + country, nil }

func style(*http.Request) (any, error) { return motif + " by " + greeter, nil }

// featured follows a link in the source tree to one product file.
func featured(*http.Request) (any, error) {
	b, err := os.ReadFile("data/featured")
	return strings.TrimSpace(string(b)), err
}

func motd(*http.Request) (any, error) {
	b, err := os.ReadFile("config/today")
	return strings.TrimSpace(string(b)), err
}
