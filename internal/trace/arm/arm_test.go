package arm

import "testing"

func TestTrappable(t *testing.T) {
	for _, c := range []struct {
		size, room, trap uint64
		want             bool
	}{
		{16, 16, 4, true}, {0, 16, 4, true}, {2, 16, 4, false}, {3, 3, 4, false},
		{32, 16, 4, false}, {1, 1, 1, true},
	} {
		if got := trappable(c.size, c.room, c.trap); got != c.want {
			t.Errorf("size %d room %d trap %d: %v", c.size, c.room, c.trap, got)
		}
	}
}
