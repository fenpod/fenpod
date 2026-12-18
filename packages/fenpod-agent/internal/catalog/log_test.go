package catalog

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAppendInstallLogCreatesFile(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "install.log")
	if err := AppendInstallLog(logPath, "step ok"); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "step ok") {
		t.Fatalf("unexpected log: %s", raw)
	}
}

func TestAppendInstallLogAppendsMultipleLines(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "install.log")
	if err := AppendInstallLog(logPath, "first"); err != nil {
		t.Fatal(err)
	}
	if err := AppendInstallLog(logPath, "second"); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(raw), "\n") < 2 {
		t.Fatalf("expected multiple lines: %s", raw)
	}
}
