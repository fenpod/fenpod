package apply

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fenpod/fenpod/packages/fenpod/internal/project"
)

func TestEnsureWorkspaceRepoZipMissingActionable(t *testing.T) {
	ws := t.TempDir()
	proj := &project.Project{WorkspaceRoot: ws}
	err := ensureWorkspaceRepoZip(proj, map[string]any{
		"url": "workspace/.fenpod/tariffproxy-repo.zip",
	})
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "checkout-tariffproxy-repo.sh") {
		t.Fatalf("got %v", err)
	}
}

func TestEnsureWorkspaceRepoZipPresent(t *testing.T) {
	ws := t.TempDir()
	zip := filepath.Join(ws, ".fenpod", "demoapp-repo.zip")
	if err := os.MkdirAll(filepath.Dir(zip), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(zip, []byte("zip"), 0o644); err != nil {
		t.Fatal(err)
	}
	proj := &project.Project{WorkspaceRoot: ws}
	if err := ensureWorkspaceRepoZip(proj, map[string]any{
		"url": "workspace/.fenpod/demoapp-repo.zip",
	}); err != nil {
		t.Fatal(err)
	}
}
