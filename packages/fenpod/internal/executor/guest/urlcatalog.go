package guest

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod/internal/agent"
	"github.com/fenpod/fenpod/packages/fenpod/internal/catalog"
	"github.com/fenpod/fenpod/packages/fenpod/internal/env"
	"github.com/fenpod/fenpod/packages/fenpod/internal/project"
)

// GuestURLCatalogInstallScriptName is the PowerShell discover/download fallback used by the agent.
const GuestURLCatalogInstallScriptName = "Install-GuestUrlCatalog.ps1"

// HostGuestURLCatalogInstallScript returns harness windows-vm/scripts/Install-GuestUrlCatalog.ps1.
func HostGuestURLCatalogInstallScript(harnessRoot string) string {
	return filepath.Join(harnessRoot, "packages", "windows-vm", "scripts", GuestURLCatalogInstallScriptName)
}

// EnsureGuestURLCatalogInstallScript copies Install-GuestUrlCatalog.ps1 onto the guest
// (discover-based manifests fall back to this script when the host mirror cannot serve them).
func EnsureGuestURLCatalogInstallScript(client *agent.Client, harnessRoot string) error {
	if client == nil {
		return fmt.Errorf("agent client required")
	}
	host := HostGuestURLCatalogInstallScript(harnessRoot)
	raw, err := os.ReadFile(host)
	if err != nil {
		return fmt.Errorf("read %s: %w (restore windows-vm/scripts/%s)", host, err, GuestURLCatalogInstallScriptName)
	}
	dest := GuestFenpodScriptsDir + `\` + GuestURLCatalogInstallScriptName
	if err := client.WriteFileRetry(dest, raw, 60*time.Second, 0); err != nil {
		return fmt.Errorf("copy %s: %w", dest, err)
	}
	return nil
}

// ResolveItemTimeoutSec returns per-item timeout from install or env default.
func ResolveItemTimeoutSec(install map[string]any) int {
	if install == nil {
		return env.GuestURLCatalogItemTimeoutSec()
	}
	switch v := install["item_timeout_sec"].(type) {
	case int:
		if v > 0 {
			return v
		}
	case int64:
		if v > 0 {
			return int(v)
		}
	case float64:
		if v > 0 {
			return int(v)
		}
	case string:
		var n int
		for _, c := range strings.TrimSpace(v) {
			if c < '0' || c > '9' {
				return env.GuestURLCatalogItemTimeoutSec()
			}
			n = n*10 + int(c-'0')
		}
		if n > 0 {
			return n
		}
	}
	return env.GuestURLCatalogItemTimeoutSec()
}

// CountGuestURLCatalogItems returns manifest item count (at least 1).
func CountGuestURLCatalogItems(proj *project.Project, install map[string]any, harnessRoot, packageID string) (int, error) {
	workspace := ""
	if proj != nil {
		workspace = proj.WorkspaceRoot
		if harnessRoot == "" {
			harnessRoot = proj.HarnessRoot
		}
	}
	if man, _ := install["manifest"].(string); strings.TrimSpace(man) != "" {
		host, _, err := catalog.MaterializeGuestURLCatalogManifest(harnessRoot, workspace, install, packageID)
		if err != nil {
			return 0, err
		}
		doc, err := catalog.LoadGuestURLCatalogManifest(host)
		if err != nil {
			return 0, err
		}
		if items, ok := doc["items"].([]any); ok && len(items) > 0 {
			return len(items), nil
		}
		return 1, nil
	}
	if items, ok := install["items"].([]any); ok && len(items) > 0 {
		return len(items), nil
	}
	return 1, nil
}

// GuestURLCatalogScriptTimeout returns host wait budget for the agent task.
// Computed as items×item_timeout + buffer, floored by install timeout_seconds /
// wait_timeout_seconds when set (large Sumex validators need more than 8×300s).
func GuestURLCatalogScriptTimeout(proj *project.Project, install map[string]any, harnessRoot, packageID string) (time.Duration, error) {
	n, err := CountGuestURLCatalogItems(proj, install, harnessRoot, packageID)
	if err != nil {
		return 0, err
	}
	perItem := ResolveItemTimeoutSec(install)
	totalSec := n*perItem + env.GuestURLCatalogScriptBufferSec()
	if totalSec <= 0 {
		totalSec = 300
	}
	if floor := installTimeoutFloorSec(install); floor > totalSec {
		totalSec = floor
	}
	return time.Duration(totalSec) * time.Second, nil
}

func installTimeoutFloorSec(install map[string]any) int {
	if install == nil {
		return 0
	}
	for _, key := range []string{"wait_timeout_seconds", "timeout_seconds"} {
		raw, ok := install[key]
		if !ok || raw == nil {
			continue
		}
		sec := 0
		switch v := raw.(type) {
		case int:
			sec = v
		case int64:
			sec = int(v)
		case float64:
			sec = int(v)
		case string:
			s := strings.TrimSpace(v)
			for _, c := range s {
				if c < '0' || c > '9' {
					sec = 0
					break
				}
				sec = sec*10 + int(c-'0')
			}
		}
		if sec > 0 {
			return sec
		}
	}
	return 0
}

// GuestURLCatalogGuestManifestPath is C:\ProgramData\fenpod\scripts\<name>.
func GuestURLCatalogGuestManifestPath(guestName string) string {
	base := filepath.Base(strings.ReplaceAll(guestName, `/`, `\`))
	return GuestScriptPathInGuest(base)
}
