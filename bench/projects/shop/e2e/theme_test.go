package e2e

import (
	"os"
	"path/filepath"
	"testing"
)

func TestThemeColor(t *testing.T) { want(t, "/theme/color", "color=white") }

func TestThemeName(t *testing.T) { want(t, "/theme/name", "theme=light") }

func TestFreeShippingLimit(t *testing.T) { want(t, "/settings/free", "free_from=5000") }

func TestSettingsLabel(t *testing.T) { want(t, "/settings/label", "label=standard") }

// importThroughLink makes a link to a fixture folder, reads through it and removes it.
func importThroughLink(t *testing.T, fixture, expected string) {
	t.Helper()
	target, err := filepath.Abs("../fixtures/" + fixture)
	if err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(os.Getenv("SHOP_WORK"), "link-"+fixture)
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	defer os.Remove(link)
	want(t, "/import?dir="+link, expected)
}

func TestImportSpring(t *testing.T) {
	importThroughLink(t, "spring", "tulip daffodil crocus 3 hyacinth 5 iris violet 2")
}

func TestImportSummer(t *testing.T) {
	importThroughLink(t, "summer", "melon peach plum 4 cherry 6 fig mango 8")
}
