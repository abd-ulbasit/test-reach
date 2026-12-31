// cenv has C code that asks for an environment variable, and a Go function that C calls.
package main

/*
#include <stdlib.h>
extern void goInner(void);
static void callsGo(void) { goInner(); }
*/
import "C"

import (
	"fmt"
	"time"

	"td/mk"
)

var goOn = make(chan bool)

//go:noinline
//export goInner
func goInner() { <-goOn }

//go:noinline
func goOuter() { C.callsGo(); goOn <- true }

//go:noinline
func ask() string { return C.GoString(C.getenv(C.CString("CHILD_VAR"))) }

func main() {
	v := ask()
	mk.Mark("setup", true)
	go goOuter()
	goOn <- true
	<-goOn
	mk.Mark("one", false)
	go goOuter()
	time.Sleep(200 * time.Millisecond) // now it waits inside C inside Go
	mk.Mark("two", false)
	mk.Mark("three", false)
	goOn <- true
	<-goOn
	fmt.Println("result", v)
}
