// Package rates holds tax rates shipped inside the library.
package rates

import (
	_ "embed"
	"strconv"
	"strings"
)

//go:embed rates.txt
var raw string

var table = map[string]int{}

func init() {
	for _, line := range strings.Split(strings.TrimSpace(raw), "\n") {
		name, value, _ := strings.Cut(line, " ")
		n, _ := strconv.Atoi(value)
		table[name] = n
	}
}

// Of is the tax rate of a region in percent.
func Of(region string) int { return table[region] }
