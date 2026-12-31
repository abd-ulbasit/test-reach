// Command fakereach stands in for reach, to test the benchmark itself.
package main

import (
	"os"

	"testreach/bench/internal/fake"
)

func main() { os.Exit(fake.Main(os.Args[1:])) }
