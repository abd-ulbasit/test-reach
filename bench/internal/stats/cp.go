// Package stats computes the upper limit for the miss rate.
//
// It exists because "no misses" is not "no risk". If the limit were too low, the report would
// promise more than the runs showed.
package stats

import "math"

// Upper is the exact one-sided Clopper-Pearson upper limit, at the given confidence, for a
// rate from which k misses were seen in n trials.
func Upper(k, n int, confidence float64) float64 {
	if n == 0 || k >= n {
		return 1
	}
	lo, hi := float64(k)/float64(n), 1.0
	for range 100 {
		mid := (lo + hi) / 2
		if atMost(k, n, mid) > 1-confidence {
			lo = mid
		} else {
			hi = mid
		}
	}
	return hi
}

// atMost is the chance of k or fewer misses in n trials when each misses with chance p.
func atMost(k, n int, p float64) float64 {
	sum := 0.0
	for i := 0; i <= k; i++ {
		sum += math.Exp(choose(n, i) + float64(i)*math.Log(p) + float64(n-i)*math.Log1p(-p))
	}
	return sum
}

// choose is the logarithm of n over i.
func choose(n, i int) float64 {
	a, _ := math.Lgamma(float64(n + 1))
	b, _ := math.Lgamma(float64(i + 1))
	c, _ := math.Lgamma(float64(n - i + 1))
	return a - b - c
}
