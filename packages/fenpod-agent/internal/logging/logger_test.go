package logging

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoggerWritesFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "logs", "agent.log")
	l, err := New(path, "debug")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	l.Info("hello", "job", "job-1")
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "hello") {
		t.Fatalf("log missing message: %q", b)
	}
}
