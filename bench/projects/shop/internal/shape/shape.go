// Package shape builds a type while running and asks what it can do. The answer depends on
// whether the same type is already written somewhere in the program.
package shape

import (
	"fmt"
	"net/http"
	"os"
	"reflect"
	"time"

	"example.com/shop/internal/web"
)

// Register adds the route.
func Register(mux *http.ServeMux) {
	if len(os.Args) > 5 {
		extra()
	}
	web.Serve(mux, "/shape", describe)
}

func describe(*http.Request) (any, error) {
	t := reflect.StructOf([]reflect.StructField{
		{Name: "Time", Type: reflect.TypeFor[time.Time](), Anonymous: true},
		{Name: "N", Type: reflect.TypeFor[int]()},
	})
	return fmt.Sprintf("extra=%t", t.NumMethod() != reflect.TypeFor[time.Time]().NumMethod()), nil
}
