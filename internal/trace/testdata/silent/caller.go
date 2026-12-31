package main

import (
	"fmt"
	"math/rand"
	"runtime"
	"sync/atomic"
	"time"

	"td/mk"
)

var (
	enough atomic.Bool
	calls  atomic.Int64
)

// callee is too big for the compiler to leave out its stack check.
//
//go:noinline
func callee(n int) int {
	var pad [256]byte
	pad[n%256] = 1
	calls.Add(1)
	return sink(pad[:]) + n
}

//go:noinline
func sink(b []byte) int { return int(b[len(b)/2]) }

//go:noinline
func caller0() {
	for !enough.Load() {
		callee(1)
	}
}

//go:noinline
func caller1() {
	for !enough.Load() {
		callee(2)
	}
}

// caller has two functions that do nothing but call another one. The runtime wants to interrupt
// them all the time, to collect garbage, and does so where the callee checks its stack.
func caller(string) string {
	runtime.GOMAXPROCS(4)
	go caller0()
	go caller1()
	go func() {
		for !enough.Load() {
			runtime.GC()
		}
	}()
	time.Sleep(100 * time.Millisecond)
	mk.Mark("setup", true)
	for i := range 400 {
		time.Sleep(time.Duration(rand.Intn(300)) * time.Microsecond)
		mk.Mark(fmt.Sprintf("t%d", i), false)
	}
	enough.Store(true)
	return fmt.Sprint(calls.Load() > 0)
}
