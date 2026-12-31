// Package theme reads settings from files, one of them behind a link in the source tree.
package theme

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"

	"example.com/shop/internal/web"
)

// Settings can be replaced by config/override.json, a file that is normally not there.
type Settings struct {
	FreeFrom int    `json:"free_from"`
	Label    string `json:"label"`
}

var defaults = Settings{FreeFrom: 5000, Label: "standard"}

// Register adds the theme routes.
func Register(mux *http.ServeMux) {
	web.Serve(mux, "/theme/color", color)
	web.Serve(mux, "/theme/name", name)
	web.Serve(mux, "/settings/free", freeFrom)
	web.Serve(mux, "/settings/label", label)
}

func color(*http.Request) (any, error) {
	b, err := os.ReadFile("config/active/colors.txt")
	return strings.TrimSpace(string(b)), err
}

func name(*http.Request) (any, error) {
	target, err := os.Readlink("config/active")
	return "theme=" + strings.TrimPrefix(target, "themes/"), err
}

func settings() (Settings, error) {
	s := defaults
	b, err := os.ReadFile("config/override.json")
	if os.IsNotExist(err) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	return s, json.Unmarshal(b, &s)
}

func freeFrom(*http.Request) (any, error) {
	s, err := settings()
	return fmt.Sprintf("free_from=%d", s.FreeFrom), err
}

func label(*http.Request) (any, error) {
	s, err := settings()
	return "label=" + s.Label, err
}
