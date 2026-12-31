//go:build !linux || (!arm64 && !amd64)

package trace

import "errors"

// Record needs ptrace and seccomp.
func Record(Options) (int, error) {
	return 0, errors.New("recording works on Linux only (arm64 and amd64)")
}
