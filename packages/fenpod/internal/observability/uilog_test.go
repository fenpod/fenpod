package observability

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAppendUILog(t *testing.T) {
	harness := t.TempDir()
	_ = os.MkdirAll(filepath.Join(harness, ".cache", "fenpod"), 0o755)
	AppendUILog(harness, "headline failure")
	AppendUILogLines(harness, []string{"  • detail"})
	raw, err := os.ReadFile(ResolveUILogPath(harness))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "headline failure") || !strings.Contains(string(raw), "detail") {
		t.Fatal(string(raw))
	}
}
