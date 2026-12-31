package main

import (
	"fmt"
	"math"
)

// addAsm is written in assembly and has no stack check.
func addAsm(a, b int) int

// unused is assembly too and is not called.
func unused() int

func main() {
	v := 0
	for i := range 100 {
		v = addAsm(v, i)
	}
	if math.IsNaN(float64(v)) {
		v = unused()
	}
	fmt.Println("result", v)
}
