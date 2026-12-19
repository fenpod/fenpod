package catalog

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/fenpod/fenpod/packages/fenpod/internal/paths"
)

const GuestURLCatalogVersion = 1

var sha256HexRe = regexp.MustCompile(`(?i)^[0-9a-f]{64}$`)

// ValidateGuestURLCatalog returns human-readable errors (empty if valid).
func ValidateGuestURLCatalog(data any) []string {
	root, ok := data.(map[string]any)
	if !ok {
		return []string{"root must be a JSON object"}
	}
	var errors []string
	if catalogVersion(root["version"]) != GuestURLCatalogVersion {
		errors = append(errors, fmt.Sprintf("version must be %d", GuestURLCatalogVersion))
	}
	items, ok := root["items"].([]any)
	if !ok || len(items) == 0 {
		errors = append(errors, "items must be a non-empty array")
		return errors
	}
	for i, item := range items {
		m, ok := item.(map[string]any)
		if !ok {
			errors = append(errors, fmt.Sprintf("items[%d] must be an object", i))
			continue
		}
		url, _ := m["url"].(string)
		hasURL := strings.TrimSpace(url) != ""
		discover, _ := m["discover"].(map[string]any)
		overview, _ := discover["overview_url"].(string)
		hasDiscover := discover != nil && strings.TrimSpace(overview) != ""
		if hasURL == hasDiscover {
			errors = append(errors, fmt.Sprintf("items[%d]: set exactly one of url or discover", i))
		}
		if sha, ok := m["sha256"]; ok && sha != nil {
			s, _ := sha.(string)
			if !sha256HexRe.MatchString(strings.TrimSpace(s)) {
				errors = append(errors, fmt.Sprintf("items[%d]: sha256 must be 64 hex chars", i))
			}
		}
		inst := "exe"
		if v, ok := m["installer"].(string); ok && strings.TrimSpace(v) != "" {
			inst = strings.ToLower(strings.TrimSpace(v))
		}
		if inst != "exe" && inst != "msi" && inst != "zip" {
			errors = append(errors, fmt.Sprintf("items[%d]: installer must be exe, msi, or zip", i))
		}
	}
	return errors
}

// LoadGuestURLCatalogManifest reads and validates a guest-url-catalog v1 JSON file.
func LoadGuestURLCatalogManifest(path string) (map[string]any, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var data any
	if err := json.Unmarshal(raw, &data); err != nil {
		return nil, loadErrorf("invalid JSON in %s: %v", path, err)
	}
	if errs := ValidateGuestURLCatalog(data); len(errs) > 0 {
		return nil, loadErrorf("%s", strings.Join(errs, "; "))
	}
	root, _ := data.(map[string]any)
	return root, nil
}

var unsafePackageID = regexp.MustCompile(`[^a-zA-Z0-9_.-]+`)

// MaterializeGuestURLCatalogManifest resolves install.manifest or inline items[]
// to a host JSON path (writing a cache file for inline catalogs).
func MaterializeGuestURLCatalogManifest(harnessRoot, workspace string, install map[string]any, packageID string) (hostPath, guestName string, err error) {
	if install == nil {
		return "", "", loadErrorf("guest_url_catalog install block missing")
	}
	if manifestRel, _ := install["manifest"].(string); strings.TrimSpace(manifestRel) != "" {
		rel := strings.ReplaceAll(strings.TrimSpace(manifestRel), "\\", "/")
		base := harnessRoot
		kind := "harness"
		if v, ok := install["script_root"].(string); ok && strings.TrimSpace(v) != "" {
			kind = strings.ToLower(strings.TrimSpace(v))
		}
		if kind == "workspace" {
			if strings.TrimSpace(workspace) == "" {
				return "", "", loadErrorf("guest_url_catalog script_root=workspace requires workspace")
			}
			base = workspace
		}
		hostPath, err = filepath.Abs(filepath.Join(base, filepath.FromSlash(rel)))
		if err != nil {
			return "", "", err
		}
		if st, err := os.Stat(hostPath); err != nil || st.IsDir() {
			return "", "", loadErrorf("manifest not found: %s", hostPath)
		}
		if _, err := LoadGuestURLCatalogManifest(hostPath); err != nil {
			return "", "", err
		}
		return hostPath, filepath.Base(rel), nil
	}
	rawItems, ok := install["items"].([]any)
	if !ok {
		return "", "", loadErrorf("guest_url_catalog requires manifest or items[]")
	}
	items := make([]any, 0, len(rawItems))
	for _, x := range rawItems {
		if m, ok := x.(map[string]any); ok {
			items = append(items, m)
		}
	}
	doc := map[string]any{"version": GuestURLCatalogVersion, "items": items}
	if ua, _ := install["user_agent"].(string); strings.TrimSpace(ua) != "" {
		doc["userAgent"] = strings.TrimSpace(ua)
	}
	if errs := ValidateGuestURLCatalog(doc); len(errs) > 0 {
		return "", "", loadErrorf("%s", strings.Join(errs, "; "))
	}
	safeID := unsafePackageID.ReplaceAllString(packageID, "-")
	safeID = strings.Trim(safeID, "-")
	if safeID == "" {
		safeID = "catalog"
	}
	cacheDir := filepath.Join(harnessRoot, ".cache", "fenpod", "guest-url-catalog")
	if err := paths.MkdirAll(cacheDir, 0o755); err != nil {
		return "", "", err
	}
	hostPath = filepath.Join(cacheDir, safeID+".json")
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return "", "", err
	}
	raw = append(raw, '\n')
	if err := os.WriteFile(hostPath, raw, 0o644); err != nil {
		return "", "", err
	}
	return hostPath, filepath.Base(hostPath), nil
}
