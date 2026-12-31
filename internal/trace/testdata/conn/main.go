package main

import (
	"fmt"
	"net"
	"os"
)

func dial(network, addr string) {
	c, err := net.Dial(network, addr)
	if err != nil {
		panic(err)
	}
	c.Close()
}

func main() {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		panic(err)
	}
	u, err := net.Listen("unix", os.Args[2])
	if err != nil {
		panic(err)
	}
	dial("tcp", l.Addr().String())
	dial("unix", os.Args[2])
	dial("tcp", os.Args[1]) // nobody recorded listens here
	uc, err := net.Dial("udp", "127.0.0.1:9")
	if err != nil {
		panic(err)
	}
	pc, _ := net.ListenPacket("udp", "127.0.0.1:0")
	pc.WriteTo([]byte("x"), &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 11})
	uc.Close()
	u.Close()
	fmt.Println("result", l.Addr(), os.Args[1])
}
