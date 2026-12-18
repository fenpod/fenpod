package deployprogress

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/fenpod/fenpod/packages/fenpod-core/progress"
)

func TestLastGuestStepReadsOnlyNewLines(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, guestToHostJSONL)
	old := `{"schema":1,"seq":1,"run_id":"r","ts":"2026-12-18T00:00:00Z","step":9,"total":9,"status":"ok"}` + "\n"
	if err := os.WriteFile(path, []byte(old), 0o644); err != nil {
		t.Fatal(err)
	}
	off := int64(len(old))
	if _, ev := lastGuestStep(path, off); ev != nil {
		t.Fatal("old line must not count")
	}
	f, _ := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o644)
	f.WriteString(`{"schema":1,"seq":2,"run_id":"r","ts":"2026-12-18T00:00:01Z","step":2,"total":4,"package_id":"git","status":"running"}` + "\n")
	f.WriteString(`{"schema":1,"seq":3,"run_id":"r","ts":"2026-12-18T00:00:02Z","step":3,"total":4,"package_id":"chrome","status":"running"}` + "\n")
	f.Close()
	_, ev := lastGuestStep(path, off)
	if ev == nil || ev.Step != 3 || ev.PackageID != "chrome" {
		t.Fatalf("got %+v", ev)
	}
	pct, msg := guestStepPct(*ev)
	if pct != 62 || msg != "chrome (3 of 4)" {
		t.Fatalf("pct=%d msg=%q", pct, msg)
	}
	if pct, _ := guestStepPct(progress.Event{Step: 4, Total: 4, Status: progress.StatusOK}); pct != 100 {
		t.Fatalf("last ok step: %d", pct)
	}
	if pct, msg := guestStepPct(progress.Event{Step: 1, Total: 2, Status: progress.StatusRunning, Message: "winget install Postman.Postman"}); pct != 25 || msg != "winget install Postman.Postman (1 of 2)" {
		t.Fatalf("first running step: %d %q", pct, msg)
	}
}
