// held opens and maps files before a mark and reads them after it. With a second argument it also
// maps its own program file as data.
package main

import (
	"fmt"
	"os"
	"syscall"

	"td/mk"
)

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func main() {
	d := os.Args[1]
	f, err := os.Open(d + "/open")
	must(err)
	dir, err := os.Open(d + "/dir")
	must(err)
	m, err := os.Open(d + "/mapped")
	must(err)
	data, err := syscall.Mmap(int(m.Fd()), 0, 4, syscall.PROT_READ, syscall.MAP_SHARED)
	must(err)
	m.Close()
	if len(os.Args) > 2 {
		self, err := os.Open(os.Args[0])
		must(err)
		own, err := syscall.Mmap(int(self.Fd()), 0, 4, syscall.PROT_READ, syscall.MAP_SHARED)
		must(err)
		self.Close()
		defer func() { fmt.Println(string(own[1:])) }()
	}
	mk.Mark("before", false)
	b := make([]byte, 4)
	_, err = f.ReadAt(b, 0)
	must(err)
	mk.Mark("after", false)
	dir.Close()
	fmt.Println("result", string(b), string(data))
}
