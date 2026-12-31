package main

import (
	"fmt"
	"time"

	"td/mk"
)

var done = make(chan int, 1)

//go:noinline
func fired() { done <- 1 }

func main() {
	time.AfterFunc(300*time.Millisecond, fired)
	mk.Mark("before", false)
	<-done
	fmt.Println("result fired")
}
