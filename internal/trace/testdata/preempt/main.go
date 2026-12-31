// preempt has three goroutines that spin in functions without calls, and one that collects
// garbage all the time. For that the runtime must interrupt the spinning ones, in any place, and
// each of them must count as running at every mark.
package main

import (
	"fmt"
	"math/rand"
	"runtime"
	"sync/atomic"
	"time"

	"td/mk"
)

var stop atomic.Bool

//go:noinline
func leaf0() {
	for !stop.Load() {
	}
}

//go:noinline
func leaf1() {
	for !stop.Load() {
	}
}

//go:noinline
func leaf2() {
	for !stop.Load() {
	}
}

func main() {
	runtime.GOMAXPROCS(5)
	for _, f := range []func(){leaf0, leaf1, leaf2} {
		go f()
	}
	go func() {
		for !stop.Load() {
			runtime.GC()
		}
	}()
	time.Sleep(100 * time.Millisecond)
	mk.Mark("setup", true)
	for i := range 200 {
		time.Sleep(time.Duration(rand.Intn(500)) * time.Microsecond)
		mk.Mark(fmt.Sprintf("t%d", i), false)
	}
	stop.Store(true)
}
