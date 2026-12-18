package setup

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFilterServicingLogLinesKeepsInstallProgress(t *testing.T) {
	raw := strings.Join([]string{
		"2026-01-01 00:00:00, Info  CBS    Appl: Evaluating package Package_1",
		"2026-01-01 00:00:01, Info  CBS    Session: 123_456 initialized",
		"2026-01-01 00:00:02, Info  CBS    Progress: Calling online provider. Phase: 1 (0%)",
		"2026-01-01 00:00:03, Info  DISM   DISM Package Manager: PID=1 Installing feature IIS-WebServer",
		"2026-01-01 00:00:04, Info  CBS    SQM: Initializing online",
	}, "\n")
	got := filterServicingLogLines(raw, 3)
	if len(got) < 2 {
		t.Fatalf("got %v", got)
	}
	joined := strings.Join(got, "\n")
	if !strings.Contains(joined, "Progress") && !strings.Contains(joined, "Installing") {
		t.Fatalf("missing useful lines: %v", got)
	}
	if strings.Contains(joined, "Appl: Evaluating") || strings.Contains(joined, "SQM:") {
		t.Fatalf("noise not filtered: %v", got)
	}
}

func TestServicingDetailFromLog(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "CBS.log")
	body := "noise\n2026-01-01 Info CBS Installing package Foo\n2026-01-01 Info CBS Progress: 50%\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	got := servicingDetailFromLog(path, "CBS: ", 2)
	if len(got) == 0 || !strings.HasPrefix(got[0], "CBS: ") {
		t.Fatalf("%v", got)
	}
}

func TestBusySuggestsServicing(t *testing.T) {
	if !busySuggestsServicing([]string{"windows servicing (TiWorker) (tiworker.exe)"}) {
		t.Fatal("expected true")
	}
	if busySuggestsServicing([]string{"cpu busy 40%"}) {
		t.Fatal("cpu alone is not servicing detail source")
	}
}
