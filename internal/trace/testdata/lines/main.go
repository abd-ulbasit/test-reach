package main

import (
	"fmt"
	"log"
	"os"
	"runtime"

	"td/mk"
)

var logger = log.New(os.Stdout, "", log.Lshortfile)

//go:noinline
func logsHere() { logger.Print("hello") }

//go:noinline
func callerHere() int {
	_, _, line, _ := runtime.Caller(0)
	return line
}

// inlinedCaller is small enough to be inlined into holder.
func inlinedCaller() int {
	_, _, line, _ := runtime.Caller(0)
	return line
}

//go:noinline
func holder() int { return inlinedCaller() }

//go:noinline
func noPosition() int { return 1 }

func main() {
	logsHere()
	a := callerHere()
	b := holder()
	noPosition()
	mk.Mark("first", false)
	logsHere()
	fmt.Println("result", a, b)
}
