// Command shopctl is the client. A test starts it many times.
package main

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
)

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: shopctl get|table PATH")
		os.Exit(2)
	}
	body, err := fetch("http://" + os.Getenv("SHOP_ADDR") + os.Args[2])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if os.Args[1] == "table" {
		body = table(body)
	}
	fmt.Print(body)
}

func fetch(address string) (string, error) {
	resp, err := http.Get(address)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("status %d: %s", resp.StatusCode, b)
	}
	return string(b), err
}

// table writes one numbered line per comma separated item.
func table(list string) string {
	var out strings.Builder
	for i, item := range strings.Split(list, ",") {
		fmt.Fprintf(&out, "%d. %s\n", i+1, item)
	}
	return out.String()
}
