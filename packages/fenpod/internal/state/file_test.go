package state

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/fenpod/fenpod/packages/fenpod/internal/catalog"
	"github.com/fenpod/fenpod/packages/fenpod/internal/project"
)

func TestEnsureAndAddRemoveState(t *testing.T) {
	ws := t.TempDir()
	proj := project.Project{WorkspaceRoot: ws}
	path, err := EnsureStateFile(proj, "dev", false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
	doc, err := LoadDocument(path)
	if err != nil {
		t.Fatal(err)
	}

	_, file, _, _ := runtime.Caller(0)
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", "..", ".."))
	cat, err := catalog.ReadFile(filepath.Join(root, "packages", "windows-vm", "fenpod-catalog.json"))
	if err != nil {
		t.Fatal(err)
	}

	doc, msg, err := AddCatalogRef(doc, cat, "win11pro", runtime.GOARCH)
	if err != nil {
		t.Fatal(err)
	}
	if msg == "" {
		t.Fatal("expected message")
	}
	windows := doc["windows"].(map[string]any)
	inst := windows["install"].(map[string]any)
	if inst["image"] != "win11pro" {
		t.Fatalf("image=%v", inst["image"])
	}

	doc, _, err = AddCatalogRef(doc, cat, "bundle:windows-app-testing", runtime.GOARCH)
	if err != nil {
		t.Fatal(err)
	}
	install := doc["install"].([]any)
	if len(install) == 0 {
		t.Fatal("expected install entry")
	}

	doc, _, err = RemoveFromState(doc, "bundle:windows-app-testing")
	if err != nil {
		t.Fatal(err)
	}
	doc, _, err = RemoveFromState(doc, "win11pro")
	if err != nil {
		t.Fatal(err)
	}
	if err := SaveDocument(path, doc); err != nil {
		t.Fatal(err)
	}
}

func TestEnsureTemplateCatalog(t *testing.T) {
	ws := t.TempDir()
	proj := project.Project{WorkspaceRoot: ws}
	path, err := EnsureStateFile(proj, "catalog", true)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(path)
	if !strings.Contains(string(raw), "ws2022-eval") {
		t.Fatalf("catalog template missing ws2022-eval: %s", raw)
	}
}
