package gen

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"testing"
)

// The planted-bug study needed new switches in the generator. Without them, a seed must still
// give the changes it gave before, or earlier rounds of the benchmark could not be repeated.
// The hash was taken before the switches were added. Change it only when the shop project or
// the generator's kinds are changed on purpose.
const shopChanges = "4f4893bcb411ad5bd1891fc78b1524a1f5e851ce737527fc4b6de2fbae657abe"

func TestSeedStillGivesTheSameChanges(t *testing.T) {
	// One target for every host, or the files of a package would differ.
	t.Setenv("GOOS", "linux")
	t.Setenv("GOARCH", "arm64")
	data, err := json.Marshal(generate(t, config(t, 11), 300))
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprintf("%x", sha256.Sum256(data)); got != shopChanges {
		t.Fatalf("the changes of seed 11 are now %s", got)
	}
}
