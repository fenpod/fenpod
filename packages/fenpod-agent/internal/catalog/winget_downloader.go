package catalog

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// winget downloads installers through Windows Delivery Optimization by default.
// In a VM behind NAT there are no peers to share with, and for servers Delivery
// Optimization cannot handle winget waits a minute before it falls back to a
// plain download. The direct downloader avoids that wait.
const wingetDirectDownloader = "wininet"

// wingetDownloaderChoice reads FENPOD_WINGET_DOWNLOADER: "" or "wininet" selects the
// direct downloader, "do" selects Delivery Optimization, "default"/"off"/"0" leaves
// winget's settings alone.
func wingetDownloaderChoice(raw string) (value string, manage bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "wininet", "direct":
		return wingetDirectDownloader, true
	case "do", "deliveryoptimization":
		return "do", true
	default:
		return "", false
	}
}

// mergeWingetDownloader returns winget settings with network.downloader set to
// value. A downloader already chosen in the file wins unless force is set, and
// a file that is not plain JSON (winget accepts comments) is left untouched.
func mergeWingetDownloader(existing []byte, value string, force bool) (out []byte, changed bool) {
	doc := map[string]any{}
	if trimmed := strings.TrimSpace(strings.TrimPrefix(string(existing), "\ufeff")); trimmed != "" {
		if err := json.Unmarshal([]byte(trimmed), &doc); err != nil {
			return existing, false
		}
	}
	network, _ := doc["network"].(map[string]any)
	if network == nil {
		if _, present := doc["network"]; present {
			return existing, false // not an object: do not guess
		}
		network = map[string]any{}
	}
	if cur, ok := network["downloader"].(string); ok && cur != "" && (!force || strings.EqualFold(cur, value)) {
		return existing, false
	}
	network["downloader"] = value
	doc["network"] = network
	if _, ok := doc["$schema"]; !ok {
		doc["$schema"] = "https://aka.ms/winget-settings.schema.json"
	}
	raw, err := json.MarshalIndent(doc, "", "    ")
	if err != nil {
		return existing, false
	}
	return append(raw, '\n'), true
}

// applyWingetDownloader writes the downloader choice into the settings file at
// path, creating it when missing. It reports whether the file changed.
func applyWingetDownloader(path, value string, force bool) (bool, error) {
	existing, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return false, err
	}
	out, changed := mergeWingetDownloader(existing, value, force)
	if !changed {
		return false, nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return false, err
	}
	tmp := path + ".fenpod-tmp"
	if err := os.WriteFile(tmp, out, 0o644); err != nil {
		return false, err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return false, err
	}
	return true, nil
}

// wingetSettingsFileFromExport reads userSettingsFile from `winget settings export`.
func wingetSettingsFileFromExport(exportJSON string) string {
	i := strings.Index(exportJSON, "{")
	if i < 0 {
		return ""
	}
	var doc struct {
		UserSettingsFile string `json:"userSettingsFile"`
	}
	if err := json.Unmarshal([]byte(exportJSON[i:]), &doc); err != nil {
		return ""
	}
	return filepath.Clean(strings.ReplaceAll(doc.UserSettingsFile, "/", string(filepath.Separator)))
}

// userWingetSettingsPath is the settings file of a signed-in user's packaged winget.
func userWingetSettingsPath(profileDir string) string {
	return filepath.Join(profileDir, "AppData", "Local", "Packages",
		"Microsoft.DesktopAppInstaller_8wekyb3d8bbwe", "LocalState", "settings.json")
}
