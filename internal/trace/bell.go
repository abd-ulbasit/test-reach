//go:build linux && (arm64 || amd64)

package trace

import (
	"fmt"
	"os"
	"sync/atomic"
	"syscall"
	"time"
)

// bell is a child that wakes the loop out of wait4: a stop of a child is the one thing that
// call reports.
type bell struct {
	pid, pipe int
	quit      chan struct{}
}

func startBell() (*bell, error) {
	self, err := os.Executable()
	if err != nil {
		return nil, fmt.Errorf("start the bell: %w", err)
	}
	var p [2]int
	if err := syscall.Pipe2(p[:], syscall.O_CLOEXEC); err != nil {
		return nil, fmt.Errorf("start the bell: %w", err)
	}
	defer syscall.Close(p[0])
	pid, err := syscall.ForkExec(self, []string{self, bellArg}, &syscall.ProcAttr{
		Files: []uintptr{uintptr(p[0]), 2, 2}, Sys: &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}})
	if err != nil {
		syscall.Close(p[1])
		return nil, fmt.Errorf("start the bell: %w", err)
	}
	syscall.SetNonblock(p[1], true) // a full pipe already holds enough rings
	return &bell{pid, p[1], make(chan struct{})}, nil
}

func (b *bell) ring() { syscall.Write(b.pipe, []byte{1}) }

func (b *bell) close() {
	close(b.quit)
	syscall.Kill(b.pid, syscall.SIGKILL)
	syscall.Close(b.pipe)
}

// watch rings for a signal, and every 20 ms while a mark is waiting.
func (b *bell) watch(abort <-chan os.Signal, pending *atomic.Int32) *atomic.Pointer[string] {
	var why atomic.Pointer[string]
	go func() {
		tick := time.NewTicker(20 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case s := <-abort:
				name := s.String()
				why.Store(&name)
				b.ring()
			case <-tick.C:
				if pending.Load() > 0 || why.Load() != nil {
					b.ring()
				}
			case <-b.quit:
				return
			}
		}
	}()
	return &why
}
