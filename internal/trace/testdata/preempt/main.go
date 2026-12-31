// preempt has eight goroutines that spin in functions without calls, on two processors. The
// runtime must interrupt them all the time, in any place, and each must count as running at
// every mark.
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

//go:noinline
func leaf3() {
	for !stop.Load() {
	}
}

//go:noinline
func leaf4() {
	for !stop.Load() {
	}
}

//go:noinline
func leaf5() {
	for !stop.Load() {
	}
}

//go:noinline
func leaf6() {
	for !stop.Load() {
	}
}

//go:noinline
func leaf7() {
	for !stop.Load() {
	}
}

func main() {
	runtime.GOMAXPROCS(2)
	for _, f := range []func(){leaf0, leaf1, leaf2, leaf3, leaf4, leaf5, leaf6, leaf7} {
		go f()
	}
	time.Sleep(200 * time.Millisecond)
	mk.Mark("setup", true)
	for i := range 100 {
		time.Sleep(time.Duration(rand.Intn(2000)) * time.Microsecond)
		mk.Mark(fmt.Sprintf("t%d", i), false)
	}
	stop.Store(true)
}
