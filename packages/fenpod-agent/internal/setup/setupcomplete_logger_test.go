package setup

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLogTailContainsOK(t *testing.T) {
	dir := t.TempDir()
	log := filepath.Join(dir, "setupcomplete.log")
	if logTailContainsOK(log) {
		t.Fatal("missing log should not be ok")
	}
	if err := os.WriteFile(log, []byte("fenpod-setupcomplete start\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if logTailContainsOK(log) {
		t.Fatal("start without ok should not match")
	}
	if err := os.WriteFile(log, []byte("fenpod-setupcomplete start\nfenpod-setupcomplete ok\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !logTailContainsOK(log) {
		t.Fatal("expected ok tail")
	}
}

func TestLogTailContainsOKIgnoresOlderLines(t *testing.T) {
	dir := t.TempDir()
	log := filepath.Join(dir, "setupcomplete.log")
	lines := make([]string, 0, 35)
	for i := 0; i < 34; i++ {
		lines = append(lines, "noise line")
	}
	lines = append(lines, "fenpod-setupcomplete ok")
	if err := os.WriteFile(log, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !logTailContainsOK(log) {
		t.Fatal("expected ok in tail window")
	}
}

func TestAppendLineCreatesFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "nested", "setupcomplete.log")
	if err := appendLine(path, "2026-01-01T00:00:00Z fenpod-setupcomplete start"); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "fenpod-setupcomplete start") {
		t.Fatalf("unexpected content: %s", raw)
	}
}

func TestSetupCompleteLoggerWritesProvisioningLog(t *testing.T) {
	dir := t.TempDir()
	logger := newSetupCompleteLogger(dir)
	logger.Write("catalog-plan-initial (SYSTEM via fenpod-agent catalog)")
	logPath := filepath.Join(dir, "setupcomplete.log")
	raw, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "catalog-plan-initial") {
		t.Fatalf("missing log line: %s", raw)
	}
}
