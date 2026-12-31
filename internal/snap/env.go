package snap

// The environment the tests will get. Only hashes of the values are kept.

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"strings"
)

// environment records the values of the tests' environment. With an environment file the list
// is whole, so a name that is not in it is known to be unset.
func (s *Snapshot) environment(file string, extra []string) error {
	add := func(entry string) error {
		name, value, ok := strings.Cut(entry, "=")
		if !ok || name == "" {
			// The line is not printed: it may be a secret.
			return fmt.Errorf("an environment entry is not NAME=value (name %q)", name)
		}
		if _, taken := s.Env[name]; taken {
			return fmt.Errorf("the environment names %s twice", name)
		}
		sum := sha256.Sum256([]byte(value))
		s.Env[name] = hex.EncodeToString(sum[:])
		return nil
	}
	if file != "" {
		b, err := os.ReadFile(file)
		if err != nil {
			return fmt.Errorf("reading the environment file: %w", err)
		}
		if text := strings.TrimSuffix(string(b), "\n"); text != "" {
			for i, line := range strings.Split(text, "\n") {
				if err := add(line); err != nil {
					return fmt.Errorf("environment file %s, line %d: %w", file, i+1, err)
				}
			}
		}
		s.EnvWhole = true
	}
	for _, entry := range extra {
		if err := add(entry); err != nil {
			return err
		}
	}
	return nil
}
