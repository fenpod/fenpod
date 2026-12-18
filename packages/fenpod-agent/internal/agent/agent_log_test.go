package agent_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/agent"
)

func TestAgentLogRecordsStartup(t *testing.T) {
	dir := t.TempDir()
	tokenPath := filepath.Join(dir, "token.txt")
	if err := os.WriteFile(tokenPath, []byte("tok"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := agent.DefaultConfig()
	cfg.Workdir = filepath.Join(dir, "work")
	cfg.TokenFile = tokenPath
	cfg.Listen = "127.0.0.1:0"
	srv, err := agent.NewServer(cfg, "tok")
	if err != nil {
		t.Fatal(err)
	}
	logPath := filepath.Join(cfg.Workdir, "logs", "agent.log")
	if err := srv.Close(); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	text := string(b)
	if !strings.Contains(text, "agent started") {
		t.Fatalf("missing startup line: %q", text)
	}
	if !strings.Contains(text, "agent stopping") {
		t.Fatalf("missing shutdown line: %q", text)
	}
}
