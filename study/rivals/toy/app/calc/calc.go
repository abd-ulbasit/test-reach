package calc

import "example.com/lib"

func UsesLib() int { return lib.Used() }

func NoLib() int { return 7 }
