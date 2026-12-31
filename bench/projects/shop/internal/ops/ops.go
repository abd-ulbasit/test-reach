// Package ops finds its actions by reflection over the methods of one type.
package ops

import (
	"fmt"
	"net/http"
	"reflect"
	"strings"

	"example.com/shop/internal/web"
)

// Actions are the methods an operator may run by name.
type Actions struct{}

// Close closes the shop.
func (Actions) Close() string { return "closed" }

// Open opens it.
func (Actions) Open() string { return "open" }

// Register adds the operator routes.
func Register(mux *http.ServeMux) {
	web.Serve(mux, "/actions", list)
	web.Serve(mux, "/actions/run", run)
}

func list(*http.Request) (any, error) {
	t := reflect.TypeOf(Actions{})
	var names []string
	for i := range t.NumMethod() {
		names = append(names, t.Method(i).Name)
	}
	return strings.Join(names, " "), nil
}

func run(r *http.Request) (any, error) {
	m := reflect.ValueOf(Actions{}).MethodByName(r.URL.Query().Get("name"))
	if !m.IsValid() {
		return nil, fmt.Errorf("no such action")
	}
	return m.Call(nil)[0].String(), nil
}
