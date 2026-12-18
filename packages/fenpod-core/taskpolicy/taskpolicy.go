package taskpolicy

import "strings"

// DefaultAllowedTasks is the runtime (post-bootstrap) agent task allow-list.
var DefaultAllowedTasks = []string{
	"artifact.fetch",
	"archive.extract",
	"windows.registry-set",
	"windows.registry-import",
	"windows.install-exe",
	"windows.install-msi",
	"windows.winget-install",
	"fenpod.catalog-package",
	"fenpod.catalog-plan",
	"fenpod.guest-provision-check",
	"fenpod.probe-plan",
	"fenpod.transfer-probe",
	"fenpod.optional-features-apply",
	"fenpod.enable-rdp",
	"fenpod.install-virtio-drivers",
	"windows.service-list",
	"windows.service-status",
	"windows.service-start",
	"windows.service-start-batch",
	"windows.service-fleet-recovery",
	"windows.service-stop",
	"fenpod.guest-url-catalog",
	"fenpod.software-inventory",
	"fenpod.guest-script",
	"fenpod.agent-upgrade",
	"fenpod.toolchain-install",
	"fenpod.repo-sync",
	"dotnet.publish",
	"windows.update-policy",
	"fenpod.guest-boot-diag",
	"windows.iis-site",
	"windows.service-install",
	"windows.service-uninstall",
}

// SetupAllowedTasks is the bootstrap/setup profile allow-list.
var SetupAllowedTasks = []string{
	"artifact.fetch",
	"archive.extract",
	"windows.registry-set",
	"windows.registry-import",
	"windows.install-exe",
	"windows.install-msi",
	"fenpod.catalog-package",
	"fenpod.catalog-plan",
	"fenpod.enable-rdp",
	"fenpod.install-virtio-drivers",
	"fenpod.guest-provision-check",
	"fenpod.probe-plan",
	"fenpod.transfer-probe",
	"fenpod.guest-boot-diag",
}

// ResolveAllowed returns configured tasks, else the profile default.
func ResolveAllowed(profile string, configured []string) []string {
	if len(configured) > 0 {
		return configured
	}
	if strings.EqualFold(strings.TrimSpace(profile), "setup") {
		return append([]string(nil), SetupAllowedTasks...)
	}
	return append([]string(nil), DefaultAllowedTasks...)
}

// Allowed reports whether taskType is on the allow-list. Empty list allows all.
func Allowed(taskType string, allowed []string) bool {
	if len(allowed) == 0 {
		return true
	}
	for _, a := range allowed {
		if strings.EqualFold(strings.TrimSpace(a), taskType) {
			return true
		}
	}
	return false
}
