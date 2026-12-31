// Command payd stands for a service outside the system under test: it is never recorded. It
// reads its settings from the source tree, as a web server in a container would.
package main

import (
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
)

func main() {
	limit, err := strconv.Atoi(strings.TrimPrefix(read("deploy/pay.conf"), "limit="))
	if err != nil {
		log.Fatal(err)
	}
	// The sign is prepared for the shop as a file, before the shop starts.
	if err := os.WriteFile(os.Args[2], []byte(read("deploy/sign.txt")), 0o644); err != nil {
		log.Fatal(err)
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile(os.Args[1], []byte(l.Addr().String()), 0o644); err != nil {
		log.Fatal(err)
	}
	http.HandleFunc("/charge", func(w http.ResponseWriter, r *http.Request) {
		cents, _ := strconv.Atoi(r.URL.Query().Get("cents"))
		fmt.Fprintf(w, "approved=%t", cents <= limit+extra)
	})
	log.Fatal(http.Serve(l, nil))
}

// extra is what the service allows above its limit.
const extra = 0

func read(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		log.Fatal(err)
	}
	return strings.TrimSpace(string(b))
}
