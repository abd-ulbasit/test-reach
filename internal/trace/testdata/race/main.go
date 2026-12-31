// race makes many threads enter the same fresh functions at once, round after round.
package main

import (
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"

	"td/mk"
)

var sum atomic.Int64

//go:noinline
func r0() { sum.Add(1) }

//go:noinline
func r1() { sum.Add(1) }

//go:noinline
func r2() { sum.Add(1) }

//go:noinline
func r3() { sum.Add(1) }

// big has a large frame, so its first instruction differs from the small ones.
//
//go:noinline
func big() {
	var pad [8192]byte
	pad[sum.Load()%8192] = 1
	sum.Add(int64(pad[0]) + 1 - int64(pad[0]))
}

func main() {
	const threads, rounds = 24, 16
	runtime.GOMAXPROCS(8)
	for round := range rounds {
		var start atomic.Bool
		var wg sync.WaitGroup
		for range threads {
			wg.Add(1)
			go func() {
				defer wg.Done()
				runtime.LockOSThread()
				for !start.Load() {
					runtime.Gosched()
				}
				r0()
				r1()
				r2()
				r3()
				big()
			}()
		}
		start.Store(true)
		wg.Wait()
		mk.Mark(fmt.Sprintf("round%d", round), false)
	}
	fmt.Println("result", sum.Load())
}
