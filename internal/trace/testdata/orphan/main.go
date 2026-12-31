// orphan starts copies of itself that start one program after the other, and kills each copy while
// it does so. A program that was just being started must go on and end: until then it holds the
// pipe. The last line says how many of the started programs wrote theirs.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sync"
	"syscall"
	"time"
)

const line = "ready\n"

func main() {
	rounds := flag.Int("n", 20, "how often each of the eight kills a copy")
	child := flag.Bool("child", false, "be one of the copies")
	flag.Parse()
	for *child {
		c := exec.Command("/bin/echo", "ready")
		c.Stdout = os.Stdout
		c.Run()
	}
	var mu sync.Mutex
	var all sync.WaitGroup
	stuck, ran := 0, 0
	for g := range 8 { // together, so that the recorder is busy and a copy waits for it more often
		all.Go(func() {
			for i := range *rounds {
				lines, err := one(time.Duration((g+8*i)%50) * 40 * time.Microsecond)
				mu.Lock()
				ran += lines
				if err != nil {
					fmt.Println("what a killed copy had started does not end:", err)
					stuck++
				}
				mu.Unlock()
			}
		})
	}
	all.Wait()
	fmt.Printf("ran %d\n", ran)
	if stuck > 0 {
		os.Exit(1)
	}
}

func one(wait time.Duration) (lines int, err error) {
	r, w, err := os.Pipe()
	if err != nil {
		return 0, err
	}
	defer r.Close()
	c := exec.Command(os.Args[0], "-child")
	c.Stdout = w
	err = c.Start()
	w.Close()
	if err != nil {
		return 0, err
	}
	first := make([]byte, len(line))
	if _, err := io.ReadFull(r, first); err != nil {
		return 0, err
	}
	time.Sleep(wait)
	if err := c.Process.Signal(syscall.SIGTERM); err != nil {
		return 0, err
	}
	c.Wait()
	r.SetReadDeadline(time.Now().Add(20 * time.Second))
	rest, err := io.ReadAll(r)
	return 1 + bytes.Count(rest, []byte(line)), err
}
