// reexec replaces itself from a thread that is not the main one.
package main

import (
	"fmt"
	"os"
	"runtime"
	"syscall"
)

//go:noinline
func secondLife() { fmt.Println("result second") }

func main() {
	if len(os.Args) > 1 {
		secondLife()
		return
	}
	done := make(chan error)
	runtime.LockOSThread() // keeps the main thread for main
	go func() {
		runtime.LockOSThread()
		done <- syscall.Exec("/proc/self/exe", []string{os.Args[0], "again"}, os.Environ())
	}()
	panic(<-done)
}
