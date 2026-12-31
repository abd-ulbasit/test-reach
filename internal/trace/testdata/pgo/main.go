// pgo asks for its own line numbers. With an argument it does so for two seconds and writes a
// CPU profile there, from which a second build is made.
package main

import (
	"fmt"
	"os"
	"runtime"
	"runtime/pprof"
	"time"
)

//go:noinline
func whereAmI() int {
	_, _, line, _ := runtime.Caller(0)
	return line
}

func main() {
	line := whereAmI()
	if len(os.Args) > 1 {
		f, err := os.Create(os.Args[1])
		if err != nil {
			panic(err)
		}
		pprof.StartCPUProfile(f)
		for end := time.Now().Add(2 * time.Second); time.Now().Before(end); {
			for range 1000 {
				whereAmI()
			}
		}
		pprof.StopCPUProfile()
		f.Close()
	}
	fmt.Println("result", line)
}
