//go:build windows

package setup_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/setup"
)

func TestRunSetupCompleteSkipsOkMarker(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "setupcomplete.ok"), []byte(""), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := setup.RunSetupComplete(setup.SetupCompleteOptions{ProvisioningRoot: root}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(root, "setupcomplete.log"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "skip (setupcomplete.ok present)") {
		t.Fatalf("log: %s", raw)
	}
}

func TestRunSetupCompleteSkipsPriorOKLog(t *testing.T) {
	root := t.TempDir()
	logPath := filepath.Join(root, "setupcomplete.log")
	if err := os.WriteFile(logPath, []byte("fenpod-setupcomplete ok\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := setup.RunSetupComplete(setup.SetupCompleteOptions{ProvisioningRoot: root}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "setupcomplete.ok")); err != nil {
		t.Fatal("expected ok marker created")
	}
}

func TestRunSetupCompleteEmptyPlanWritesOK(t *testing.T) {
	root := t.TempDir()
	catalogDir := filepath.Join(root, "catalog")
	if err := os.MkdirAll(catalogDir, 0o755); err != nil {
		t.Fatal(err)
	}
	plan := `{"version":1,"role":"initial","steps":[]}`
	if err := os.WriteFile(filepath.Join(catalogDir, "catalog-plan-initial.json"), []byte(plan), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := setup.RunSetupComplete(setup.SetupCompleteOptions{ProvisioningRoot: root}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(root, "setupcomplete.log"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	if !strings.Contains(text, "fenpod-setupcomplete start") || !strings.Contains(text, "fenpod-setupcomplete ok") {
		t.Fatalf("log: %s", text)
	}
}

func TestRunSetupCompleteRecordsHostPackages(t *testing.T) {
	root := t.TempDir()
	catalogDir := filepath.Join(root, "catalog")
	if err := os.MkdirAll(catalogDir, 0o755); err != nil {
		t.Fatal(err)
	}
	plan := `{"version":1,"role":"initial","steps":[{"package_id":"vc-redist-x64","provider":"exe","artifact_path":"C:\\missing.exe"}]}`
	if err := os.WriteFile(filepath.Join(catalogDir, "catalog-plan-initial.json"), []byte(plan), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FENPOD_SETUPCOMPLETE_STRICT", "0")
	if err := setup.RunSetupComplete(setup.SetupCompleteOptions{ProvisioningRoot: root}); err != nil {
		t.Fatal(err)
	}
	recordPath := filepath.Join(root, "setupcomplete-host-packages.json")
	raw, err := os.ReadFile(recordPath)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Version    int      `json:"version"`
		PackageIDs []string `json:"package_ids"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Version != 1 || len(doc.PackageIDs) != 1 || doc.PackageIDs[0] != "vc-redist-x64" {
		t.Fatalf("record: %+v", doc)
	}
}
