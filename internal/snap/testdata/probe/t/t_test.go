package t

import "testing"

func TestOne(t *testing.T) {
	if F() != 1 {
		t.Fatal("no")
	}
}
