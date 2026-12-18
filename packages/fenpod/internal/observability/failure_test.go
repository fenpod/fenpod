package observability

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fenpod/fenpod/packages/fenpod/internal/project"
)

func TestAgentDebugUIURL(t *testing.T) {
	got := AgentDebugUIURL("127.0.0.1", 18080)
	if got != "http://127.0.0.1:18080/ui/login" {
		t.Fatalf("%s", got)
	}
}

func TestFormatOperationFailureNestedErrorsAndUI(t *testing.T) {
	harness := t.TempDir()
	_ = os.MkdirAll(filepath.Join(harness, "packages", "windows-vm"), 0o755)
	_ = os.WriteFile(filepath.Join(harness, "packages", "windows-vm", "image-manifest.json"), []byte("{}"), 0o644)
	ws := t.TempDir()
	lines := FormatOperationFailure(FailureReport{
		Headline:             "2 guest install(s) failed",
		Errors:               []string{"app-installer: winget missing", "chrome: exit 1603", "app-installer: winget missing"},
		HarnessRoot:          harness,
		Project:              &project.Project{WorkspaceRoot: ws, HarnessRoot: harness},
		IncludeGuestLogHints: true,
	})
	blob := strings.Join(lines, "\n")
	if !strings.Contains(blob, "2 guest install(s) failed") {
		t.Fatal(blob)
	}
	if !strings.Contains(blob, "app-installer: winget missing") || !strings.Contains(blob, "chrome: exit 1603") {
		t.Fatal(blob)
	}
	if strings.Count(blob, "app-installer: winget missing") != 1 {
		t.Fatal("expected dedupe")
	}
	if !strings.Contains(blob, "/ui/login") {
		t.Fatal(blob)
	}
	if !strings.Contains(blob, "Operational log:") {
		t.Fatal(blob)
	}
	if !strings.Contains(blob, "guest-diagnostics") {
		t.Fatal(blob)
	}
}

func TestPersistDiagnosticBundle(t *testing.T) {
	ws := t.TempDir()
	harness := t.TempDir()
	proj := &project.Project{WorkspaceRoot: ws, HarnessRoot: harness}
	path, err := PersistDiagnosticBundle(proj, harness, "catalog apply", 1, map[string]string{
		"catalog-plan": "Install-FenpodCatalogPlan start\nERROR boom\n",
	})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(raw), "ERROR boom") {
		t.Fatalf("%s %v", raw, err)
	}
}
