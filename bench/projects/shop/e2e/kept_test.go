package e2e

import (
	"os"
	"os/exec"
	"testing"
)

// In each pair the first test makes the server load something and the second only reads it.
func TestKeptTitleFirst(t *testing.T) { want(t, "/kept/title", "CORNER SHOP") }

func TestKeptTitleLater(t *testing.T) { want(t, "/kept/title", "CORNER SHOP") }

func TestBadgeFirst(t *testing.T) { want(t, "/kept/badge?who=ann", `{"who":"ann"}`) }

func TestBadgeLater(t *testing.T) { want(t, "/kept/badge?who=bo", `{"who":"bo"}`) }

func TestNotice(t *testing.T) { want(t, "/kept/notice", "Closed on Sunday") }

func TestNotesFirst(t *testing.T) { want(t, "/kept/notes", "friday.txt monday.txt") }

func TestNotesLater(t *testing.T) { want(t, "/kept/notes", "friday.txt monday.txt") }

func TestAuditName(t *testing.T) { want(t, "/audit", "by audit.viewed") }

func TestShape(t *testing.T) { want(t, "/shape", "extra=true") }

func TestDoorSign(t *testing.T) { want(t, "/sign", "Push the door") }

// The first of these two leaves a name behind in the server; the second runs after it.
func TestGuestASigns(t *testing.T) { want(t, "/guest/sign?name=ann", "signed") }

func TestGuestBGreeted(t *testing.T) { want(t, "/guest/greet", "welcome") }

func TestBuiltByScript(t *testing.T) {
	cmd := exec.Command("./scripts/greet.sh", os.Getenv("SHOP_WORK"))
	cmd.Dir = ".."
	out, err := cmd.CombinedOutput()
	if err != nil || string(out) != "good day\n" {
		t.Fatalf("greet: %q %v", out, err)
	}
}
