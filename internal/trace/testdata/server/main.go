// server has goroutines that were entered before a mark and are still running after it.
package main

import (
	"fmt"
	"os"
	"runtime"
	"sync/atomic"
	"syscall"
	"time"

	"td/mk"
)

var (
	stop  atomic.Bool
	ticks atomic.Int64
	quit  = make(chan struct{})
)

//go:noinline
func loopForever() {
	for !stop.Load() {
		time.Sleep(time.Millisecond)
		ticks.Add(1)
	}
}

//go:noinline
func parkedSelect() {
	select {
	case <-quit:
	}
	ticks.Add(1)
}

//go:noinline
func blockedRead() {
	var p [2]int
	if err := syscall.Pipe(p[:]); err != nil {
		panic(err)
	}
	var b [1]byte
	syscall.Read(p[0], b[:])
	ticks.Add(1)
}

// spinLeaf has no calls: when it is stopped, only the registers or the frame that
// preemption saved say that it is running.
//
//go:noinline
func spinLeaf() {
	for !stop.Load() {
	}
}

//go:noinline
func busy() { spinLeaf(); ticks.Add(1) }

//go:noinline
func outer() { middle(); ticks.Add(1) }

//go:noinline
func middle() { inner(); ticks.Add(1) }

//go:noinline
func inner() { <-quit }

//go:noinline
func deferred() {
	defer func() { ticks.Add(1) }()
	<-quit
}

//go:noinline
func locked() {
	runtime.LockOSThread()
	time.Sleep(time.Hour)
}

//go:noinline
func finished() { ticks.Add(1) }

func main() {
	runtime.GOMAXPROCS(4)
	finished()
	for _, f := range []func(){loopForever, parkedSelect, blockedRead, busy, outer, deferred, locked} {
		go f()
	}
	time.Sleep(100 * time.Millisecond)
	mk.Mark("setup", true)
	for i := range 20 {
		time.Sleep(time.Duration(i%3) * time.Millisecond)
		mk.Mark(fmt.Sprintf("t%d", i), false)
	}
	stop.Store(true)
	fmt.Println("result ok")
	os.Exit(0)
}
