package main

import (
	"fmt"
	"os"
	"os/exec"

	"td/mk"
)

//go:noinline
func run(name string, args ...string) {
	c := exec.Command(name, args...)
	c.Stdout, c.Stderr = os.Stdout, os.Stderr
	if err := c.Run(); err != nil {
		panic(err)
	}
}

//go:noinline
func afterChildren() { fmt.Println("done") }

func main() {
	for i := range 3 {
		run(os.Args[1], fmt.Sprint(i))
	}
	run("/bin/sh", "-c", "cat /etc/hostname >/dev/null; true")
	mk.Mark("children", false)
	// The parent's own traps must still work after its children.
	afterChildren()
}
