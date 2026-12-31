// door calls an assembly function past its first instruction, as some libraries do that keep
// several entries in one block of assembly.
package main

import "fmt"

// twoDoors gives 1 when it is entered at its start.
func twoDoors() int

// second calls twoDoors at its second door, which gives 2.
func second() int

func main() {
	if false {
		twoDoors()
	}
	fmt.Println("result", second())
}
