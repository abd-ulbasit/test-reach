// srv is a server that is started afresh for every test.
package main

import (
	"fmt"
	"net"
)

//go:noinline
func serve(l net.Listener) {
	for {
		c, err := l.Accept()
		if err != nil {
			return
		}
		c.Close()
	}
}

func main() {
	l, err := net.Listen("tcp", "127.0.0.1:18765")
	if err != nil {
		panic(err)
	}
	fmt.Println("ready")
	serve(l)
}
