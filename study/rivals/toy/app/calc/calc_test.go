package calc

import "testing"

func TestUsesLib(t *testing.T) {
	if UsesLib() != 1 {
		t.Fatal("bad")
	}
}

func TestNoLib(t *testing.T) {
	if NoLib() != 7 {
		t.Fatal("bad")
	}
}
