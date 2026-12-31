package main

import (
	"fmt"
	"os"
)

//go:noinline
func alpha(n int) int { return beta(n) + 1 }

//go:noinline
func beta(n int) int { return n * 2 }

//go:noinline
func neverCalled() int { return 7 }

// deep grows the stack, so functions are entered again after the stack moved.
//
//go:noinline
func deep(n int) int {
	var pad [512]byte
	pad[n%512] = 1
	if n == 0 {
		return int(pad[0])
	}
	return deep(n-1) + int(pad[1])
}

func main() {
	v := alpha(20) + deep(2000)
	if len(os.Args) > 5 {
		v += neverCalled()
	}
	fmt.Println("result", v)
}
