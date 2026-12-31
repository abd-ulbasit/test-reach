// watch asks to be told about changes to the folder of its first argument, and to its second one.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

func main() {
	fd, err := syscall.InotifyInit1(0)
	if err != nil {
		panic(err)
	}
	for _, p := range []string{filepath.Dir(os.Args[1]), os.Args[2]} {
		_, err := syscall.InotifyAddWatch(fd, p, syscall.IN_MODIFY)
		fmt.Println(p, err)
	}
}
