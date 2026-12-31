// sig sends itself real SIGTRAPs; the recorder must pass them on.
package main

import (
	"fmt"
	"os"
	"os/signal"
	"syscall"
)

func main() {
	c := make(chan os.Signal, 8)
	signal.Notify(c, syscall.SIGTRAP)
	n := 0
	for range 5 {
		syscall.Kill(os.Getpid(), syscall.SIGTRAP)
		<-c
		n++
	}
	fmt.Println("result", n)
}
