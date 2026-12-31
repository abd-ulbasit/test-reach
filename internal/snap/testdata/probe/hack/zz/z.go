// Package zz does something at start-up.
package zz

import "os"

func init() {
	if os.Getenv("ZZ2") != "" {
		os.Exit(3)
	}
}
