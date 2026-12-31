// Command payd stands for a service outside the system under test: it is never recorded. It
// reads its settings from the source tree, as a web server in a container would.
package main

import (
	"fmt"
	"log"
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
	if err := os.WriteFile(os.Getenv("PAY_SIGN"), []byte(read("deploy/sign.txt")), 0o644); err != nil {
		log.Fatal(err)
	}
	http.HandleFunc("/charge", func(w http.ResponseWriter, r *http.Request) {
		cents, _ := strconv.Atoi(r.URL.Query().Get("cents"))
		fmt.Fprintf(w, "approved=%t", cents <= limit+extra)
	})
	log.Fatal(http.ListenAndServe(os.Getenv("PAY_ADDR"), nil))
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
