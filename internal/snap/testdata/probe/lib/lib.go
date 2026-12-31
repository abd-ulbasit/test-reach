// Package lib holds code that is compiled into its users: a generic and an inlined function.
package lib

import "cmp"

// Max is generic, so its body is compiled by the package that uses it.
//
//go:noinline
func Max[T cmp.Ordered](a, b T) T {
	if a > b {
		return a
	}
	return b
}

// Twice is small enough to be inlined.
func Twice(n int) int { return n * 2 }

// Big is too large to inline without a profile.
func Big(n int) int {
	for i := range n {
		n += i*i%7 + i*3%11 + i*5%13 + i*7%17
		n ^= n<<3 | n>>5
		n += i*31%37 + i*41%43 + n*47%53 + n*59%61
		n ^= i<<7 | n>>11 | i<<13 | n>>17
		n += n%19 + n%23 + n%29 + n%31
	}
	return n
}
