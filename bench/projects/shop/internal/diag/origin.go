package diag

import (
	"fmt"
	"net/http"
	"path/filepath"
	"runtime"
)

// here says where it was called from.
func here() (file string, line int) {
	_, file, line, _ = runtime.Caller(1)
	return filepath.Base(file), line
}

func origin(*http.Request) (any, error) {
	file, line := here()
	return fmt.Sprintf("raised at %s:%d", file, line), nil
}
