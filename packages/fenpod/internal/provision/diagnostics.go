package provision

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/fenpod/fenpod/packages/fenpod/internal/paths"
)

func diagnosticsManifestPath(harnessRoot string) string {
	return filepath.Join(harnessRoot, paths.WindowsVMRelpath(), "diagnostics.manifest.json")
}

func loadDiagnosticsManifest(harnessRoot string) ([][2]string, error) {
	path := diagnosticsManifestPath(harnessRoot)
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var doc struct {
		Files []map[string]any `json:"files"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	var items [][2]string
	for _, entry := range doc.Files {
		harnessRel, _ := entry["harness"].(string)
		guestRel, _ := entry["guest"].(string)
		harnessRel = strings.TrimSpace(harnessRel)
		guestRel = strings.ReplaceAll(strings.TrimSpace(guestRel), "\\", "/")
		if harnessRel == "" || guestRel == "" {
			continue
		}
		hostPath := filepath.Join(harnessRoot, filepath.FromSlash(harnessRel))
		if _, err := os.Stat(hostPath); err != nil {
			return nil, fmt.Errorf("diagnostics harness file missing: %s", hostPath)
		}
		items = append(items, [2]string{hostPath, guestRel})
	}
	return items, nil
}

func CopyGuestHostToolsToStaging(staging, harnessRoot string) error {
	hr := resolvedHarnessRoot(harnessRoot)
	items, err := loadDiagnosticsManifest(hr)
	if err != nil {
		real := resolvedHarnessRoot("")
		items, err = loadDiagnosticsManifest(real)
		if err != nil {
			return err
		}
		hr = real
	}
	_ = hr
	for _, item := range items {
		hostPath, guestRel := item[0], strings.ReplaceAll(item[1], "\\", "/")
		if guestRel == "diagnostics.manifest.json" {
			if err := copyFile(hostPath, filepath.Join(staging, "diagnostics.manifest.json")); err != nil {
				return err
			}
			if err := copyFile(hostPath, filepath.Join(staging, "scripts", "diagnostics.manifest.json")); err != nil {
				return err
			}
			continue
		}
		if err := copyFile(hostPath, filepath.Join(staging, filepath.FromSlash(guestRel))); err != nil {
			return err
		}
	}
	return nil
}
