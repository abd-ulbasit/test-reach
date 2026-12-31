// types makes reflect look types up by their names.
package main

import (
	"fmt"
	"reflect"
)

type thing struct{ a int }

func main() {
	t := reflect.TypeOf(thing{})
	fmt.Println("result", reflect.MapOf(t, t), reflect.ArrayOf(4, t))
}
