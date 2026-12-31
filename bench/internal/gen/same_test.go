package gen

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"testing"
)

// The planted-bug study needed new switches in the generator. Without them, a seed must still
// give the changes it gave before, or earlier rounds of the benchmark could not be repeated.
// Code from before the switches gives this hash too. Change it only when the shop project or
// the generator's kinds are changed on purpose.
const shopChanges = "464675f685a2795a8f5fae73bec4b8bbe9b0b40efab9dba32d60cb58406bd2af"

func TestSeedStillGivesTheSameChanges(t *testing.T) {
	// One target for every host, or the files of a package would differ.
	t.Setenv("GOOS", "linux")
	t.Setenv("GOARCH", "arm64")
	// Only what a change is, so that a new field of change.Change does not look like other changes.
	var lines []any
	for _, c := range generate(t, config(t, 11), 300) {
		lines = append(lines, []any{c.ID, c.Kind, c.Sub, c.Where, c.Desc, c.Edits, c.Env})
	}
	data, err := json.Marshal(lines)
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprintf("%x", sha256.Sum256(data)); got != shopChanges {
		t.Fatalf("the changes of seed 11 are now %s", got)
	}
}
