// Command probe is small on purpose: every test variant is one edit of it.
package main

import (
	"embed"
	"os"
	"runtime/debug"

	"example.com/dep"
	"example.com/probe/asm"
	"example.com/probe/lib"
)

//go:embed files
var files embed.FS

type probeT struct {
	A int    `json:"a"`
	B string `json:"b"`
}

var version = "dev"

var probeS = "hello"
var PA = &probeT{1, "x"}
var PB = PA
var probeSl = []string{"a", "b"}
var probeM = map[string]int{"k1": 1, "k2": 2}

var swapA = 11
var swapB = 22

var takeA = "first"
var takeB = "second"

var hook = debug.ReadBuildInfo

//go:noinline
func probeUsed(n int) int { return n*3 + 1 }

//go:noinline
func probeTwo(n int) int { return n*5 + 1 }

func small(n int) int { return n + 7 }

func probeUnused(n int) int { return n*11 + 5 }

//go:noinline
func readSwap() int { return swapA*1000 + swapB }

//go:noinline
func readTake() string { return takeA + takeB }

//go:noinline
func readShared() {
	var x any = *PA
	PB.A++
	println(x, PA.A, PB.A)
}

//go:noinline
func readData() {
	println(probeS, probeSl[0], probeSl[1], probeM["k1"], version)
}

//go:noinline
func readFiles() {
	b, _ := files.ReadFile("files/a.txt")
	println(string(b))
}

func init() {
	if os.Getenv("ZZ_PROBE") != "" {
		info, _ := hook()
		println(probeUsed(3), probeTwo(4), small(len(os.Args)), readSwap(), readTake(), info)
	}
}

func main() {
	readShared()
	readData()
	readFiles()
	println(asm.Add(1, 2), lib.Max(3, 4), lib.Twice(len(os.Args)), dep.Value())
	println(lib.Big(len(os.Args)))
}
