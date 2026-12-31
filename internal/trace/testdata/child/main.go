package main

import (
	"fmt"
	"os"
)

//go:noinline
func childWork() string { return os.Getenv("CHILD_VAR") }

func main() { fmt.Println("child", os.Args[1:], childWork()) }
