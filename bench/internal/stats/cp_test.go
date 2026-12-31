package stats

import (
	"math"
	"testing"
)

func near(t *testing.T, k, n int, want float64) {
	t.Helper()
	if got := Upper(k, n, 0.95); math.Abs(got-want) > 0.0005 {
		t.Errorf("Upper(%d, %d) = %.5f, want %.5f", k, n, got, want)
	}
}

// Known values: closed forms at the two ends, table values in between.
func TestUpper(t *testing.T) {
	near(t, 0, 10, 1-math.Pow(0.05, 0.1))
	near(t, 0, 59, 1-math.Pow(0.05, 1.0/59))
	near(t, 4, 5, math.Pow(0.95, 0.2))
	near(t, 1, 5, 0.65741)
	near(t, 5, 100, 0.10225)
	near(t, 1, 100, 0.04656)
	near(t, 0, 0, 1)
	near(t, 3, 3, 1)
}

// "3 divided by N" is only close: the exact limit is below it.
func TestUpperBelowRuleOfThree(t *testing.T) {
	for _, n := range []int{20, 100, 1000} {
		if got := Upper(0, n, 0.95); got >= 3/float64(n) || got < 2.5/float64(n) {
			t.Errorf("Upper(0, %d) = %f", n, got)
		}
	}
}
