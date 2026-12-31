package e2e

import (
	"runtime"
	"testing"
)

func TestActions(t *testing.T) { want(t, "/actions", "Close Open") }

func TestRunAction(t *testing.T) { want(t, "/actions/run?name=Open", "open") }

func TestErrorOrigin(t *testing.T) { want(t, "/origin", "raised at origin.go:17") }

func TestVersion(t *testing.T) { want(t, "/version", "version=1.4.0") }

func TestModuleVersion(t *testing.T) { want(t, "/version/module", "shoplib=v1.2.0") }

func TestBuildFlags(t *testing.T) { want(t, "/version/flags", "flags:") }

// The server reads its own file as ELF, so this only means something on Linux.
func TestSymbols(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("ELF only")
	}
	want(t, "/version/symbols", "symbols=true")
}

func TestPipeline(t *testing.T) { want(t, "/pipeline", "alpha beta") }

func TestFirstStage(t *testing.T) { want(t, "/pipeline/first", "first=alpha") }

func TestStartSteps(t *testing.T) { want(t, "/pipeline/steps", "load serve") }

func TestMotto(t *testing.T) { want(t, "/motto", "fresh every day") }

func TestWorkerEmail(t *testing.T) {
	want(t, "/jobs/add?job=email/ann", "queued")
	eventually(t, "/jobs/result?job=email/ann", "mail sent to ann")
}

func TestWorkerResize(t *testing.T) {
	want(t, "/jobs/add?job=resize/800", "queued")
	eventually(t, "/jobs/result?job=resize/800", "resized to 400")
}

func TestReminder(t *testing.T) {
	want(t, "/remind?who=bob", "scheduled")
	eventually(t, "/jobs/result?job=remind/bob", "reminded bob")
}

func TestStats(t *testing.T) { eventually(t, "/stats", "score=42") }

func TestHeartbeat(t *testing.T) { eventually(t, "/heartbeat", "alive=true") }

func TestChecksum(t *testing.T) { want(t, "/checksum?n=4711", "sum=13") }

func TestParcelCode(t *testing.T) { want(t, "/parcel?n=23", "PX-1023") }

func TestReport(t *testing.T) { want(t, "/report?total=12", "REPORT\ntotal=12") }

func TestReportTitle(t *testing.T) { want(t, "/report/title", "title=REPORT") }

func TestPayment(t *testing.T) { want(t, "/pay?cents=500", "approved=true") }
