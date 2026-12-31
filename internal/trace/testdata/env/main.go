package main

import (
	"fmt"
	"os"
	"syscall"

	"td/mk"
)

func main() {
	a := os.Getenv("REACH_SET")
	_, ok := os.LookupEnv("REACH_UNSET")
	os.Setenv("REACH_OWN", "mine")
	c, _ := syscall.Getenv("REACH_OWN")
	// Several times: the probe stays.
	for range 5 {
		a = os.Getenv("REACH_SET")
	}
	mk.Mark("byname", false)
	d := os.Getenv("REACH_LATER")
	mk.Mark("again", false)
	n := len(os.Environ())
	fmt.Println("result", a, ok, c, d, n > 0)
}
