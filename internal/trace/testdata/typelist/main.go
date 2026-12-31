// typelist finds a type by its name in the runtime's list of all types, as
// github.com/modern-go/reflect2 does (TypeByName).
package main

import (
	"fmt"
	"os"
	"reflect"
	"unsafe"
)

//go:linkname typelinks reflect.typelinks
func typelinks() (sections []unsafe.Pointer, offsets [][]int32)

type secret struct{ Field int }

// other keeps the type in the program. It is not called.
//
//go:noinline
func other() any { return &secret{} }

//go:noinline
func byName(name string) reflect.Type {
	sections, offsets := typelinks()
	for i, base := range sections {
		for _, off := range offsets[i] {
			t := reflect.TypeOf(0)
			(*[2]unsafe.Pointer)(unsafe.Pointer(&t))[1] = unsafe.Add(base, off)
			if t.String() == name {
				return t
			}
		}
	}
	return nil
}

func main() {
	if len(os.Args) > 5 {
		// Any program that can make map types has reflect.typesByString, and nearly all have it.
		fmt.Println(other(), reflect.MapOf(reflect.TypeOf(0), reflect.TypeOf("")))
	}
	fmt.Println("result", byName("*main.secret").Elem().Field(0).Name)
}
