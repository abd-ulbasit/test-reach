package jobs

import (
	"fmt"
	"net/http"
	"time"
)

var (
	ticks int
	score int
)

// loop was entered before the first test and never returns.
func loop() {
	for range time.Tick(20 * time.Millisecond) {
		refresh()
	}
}

// refresh only ever runs from the loop.
func refresh() {
	mu.Lock()
	defer mu.Unlock()
	ticks++
	score = 6 * 7
}

func stats(*http.Request) (any, error) {
	mu.Lock()
	defer mu.Unlock()
	return fmt.Sprintf("score=%d", score), nil
}

func heartbeat(*http.Request) (any, error) {
	mu.Lock()
	defer mu.Unlock()
	return fmt.Sprintf("alive=%t", ticks > 0), nil
}
