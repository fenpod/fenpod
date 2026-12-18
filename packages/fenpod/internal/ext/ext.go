// Package ext holds Community extension registries.
//
// Public OSS ships empty (or minimal) hooks. Pro packages register
// implementations at init via blank-import of fenpod-pro/register.
// There must be no Pro feature bodies behind edition checks in this tree.
package ext

import (
	"errors"
	"net/http"
	"sort"
	"sync"
)

// HostCLIHandler handles a top-level CLI verb (e.g. "cache") after Community
// dispatch fails to find a built-in command — or replaces optional verbs.
type HostCLIHandler func(args []string) error

// ArtifactRouteRegistrar adds optional HTTP routes (e.g. /mirror/) to the
// artifact server mux. Community never registers mirror routes.
// host is typically *artifact.Server (passed from NewServer).
type ArtifactRouteRegistrar func(mux *http.ServeMux, host any)

// InstallHandoff identifies the active install-media handoff policy.
// QEMU handoff *bodies* stay in Community for boot credibility; Pro replaces
// the registered name (and may later supply recovery strategies via this hook).
type InstallHandoff interface {
	Name() string
}

// ProvisioningPolicy controls SetupComplete fail-closed behaviour.
// Community warns; Pro may fail closed.
type ProvisioningPolicy interface {
	Name() string
	FailClosed() bool
}

// ScratchResume identifies from-scratch / diagnose depth.
// Checkpoint and durable-skip stay in Community; Pro marks fuller resume tooling.
type ScratchResume interface {
	Name() string
	// RichResume is true when Pro scratch/diagnose extensions are linked.
	RichResume() bool
}

var (
	mu sync.RWMutex

	hostCLI            = map[string]HostCLIHandler{}
	artifactRegistrars []ArtifactRouteRegistrar
	installHandoff     InstallHandoff
	provisioningPolicy ProvisioningPolicy
	scratchResume      ScratchResume
)

// RegisterHostCLI registers an optional top-level CLI verb (e.g. "cache").
// Later registrations for the same verb replace earlier ones.
func RegisterHostCLI(verb string, h HostCLIHandler) {
	if verb == "" || h == nil {
		return
	}
	mu.Lock()
	defer mu.Unlock()
	hostCLI[verb] = h
}

// LookupHostCLI returns a Pro/extension CLI handler when registered.
func LookupHostCLI(verb string) (HostCLIHandler, bool) {
	mu.RLock()
	defer mu.RUnlock()
	h, ok := hostCLI[verb]
	return h, ok
}

// RegisterArtifactRoutes appends a mux route pack (Pro host mirror, etc.).
func RegisterArtifactRoutes(r ArtifactRouteRegistrar) {
	if r == nil {
		return
	}
	mu.Lock()
	defer mu.Unlock()
	artifactRegistrars = append(artifactRegistrars, r)
}

// ApplyArtifactRoutes runs all registered route packs against mux.
func ApplyArtifactRoutes(mux *http.ServeMux, host any) {
	mu.RLock()
	regs := append([]ArtifactRouteRegistrar(nil), artifactRegistrars...)
	mu.RUnlock()
	for _, r := range regs {
		r(mux, host)
	}
}

// RegisterInstallHandoff sets the active handoff policy implementation.
func RegisterInstallHandoff(h InstallHandoff) {
	mu.Lock()
	defer mu.Unlock()
	installHandoff = h
}

// GetInstallHandoff returns the registered handoff policy, if any.
func GetInstallHandoff() InstallHandoff {
	mu.RLock()
	defer mu.RUnlock()
	return installHandoff
}

// RegisterProvisioningPolicy sets SetupComplete policy.
func RegisterProvisioningPolicy(p ProvisioningPolicy) {
	mu.Lock()
	defer mu.Unlock()
	provisioningPolicy = p
}

// GetProvisioningPolicy returns the active policy (may be nil → Community default).
func GetProvisioningPolicy() ProvisioningPolicy {
	mu.RLock()
	defer mu.RUnlock()
	return provisioningPolicy
}

// RegisterScratchResume sets scratch/diagnose resume behaviour.
func RegisterScratchResume(s ScratchResume) {
	mu.Lock()
	defer mu.Unlock()
	scratchResume = s
}

// GetScratchResume returns the registered scratch resume impl, if any.
func GetScratchResume() ScratchResume {
	mu.RLock()
	defer mu.RUnlock()
	return scratchResume
}

// ErrNotHandled is returned by a LicenseCLIHandler that leaves the
// sub-command to the Community implementation.
var ErrNotHandled = errors.New("not handled by extension")

// LicenseCLIHandler handles `fenpod license <sub> …` (args exclude <sub>).
type LicenseCLIHandler func(args []string) error

var (
	licenseCLI = map[string]LicenseCLIHandler{}
	proHint    func(status string) string
)

// RegisterLicenseCLI adds or overrides a `fenpod license` sub-command.
func RegisterLicenseCLI(sub string, h LicenseCLIHandler) {
	if sub == "" || h == nil {
		return
	}
	mu.Lock()
	defer mu.Unlock()
	licenseCLI[sub] = h
}

// LookupLicenseCLI returns the extension handler for a licence sub-command.
func LookupLicenseCLI(sub string) (LicenseCLIHandler, bool) {
	mu.RLock()
	defer mu.RUnlock()
	h, ok := licenseCLI[sub]
	return h, ok
}

// LicenseCLISubs lists the registered extension licence sub-commands.
func LicenseCLISubs() []string {
	mu.RLock()
	defer mu.RUnlock()
	out := make([]string, 0, len(licenseCLI))
	for k := range licenseCLI {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// RegisterProHint sets the text appended to "<feature> is a Fenpod Pro
// feature — …" messages. status is the licence status (missing, expired…).
func RegisterProHint(f func(status string) string) {
	mu.Lock()
	defer mu.Unlock()
	proHint = f
}

// ProHint returns the registered hint for status ("" when none).
func ProHint(status string) string {
	mu.RLock()
	f := proHint
	mu.RUnlock()
	if f == nil {
		return ""
	}
	return f(status)
}

// InstalledDiskRequest describes one VM and the install it would get, so an
// extension can decide whether a finished Windows install can be reused for it.
type InstalledDiskRequest struct {
	VMName   string
	VMDir    string
	DiskPath string
	// InstallISO is the prepared install media the VM is (or would be) installed from.
	InstallISO string
	// InstallFingerprint identifies everything that goes into that install: the
	// Windows media, the answer file and the files staged for first boot.
	InstallFingerprint string
	// AgentToken is the guest agent token built into InstallISO.
	AgentToken string
	DiskGB     int
	// Arch is the guest architecture (amd64, arm64); Firmware the firmware image.
	Arch     string
	Firmware string
	// SoftwareFingerprint identifies the software installed on top of Windows
	// (the catalog plan and the scripts it runs). Empty means Windows alone. A
	// store keeps the two apart: a disk saved with software is only handed out
	// for a request with the same fingerprint.
	SoftwareFingerprint string
}

// InstalledDiskCache keeps a finished Windows install so that building the same
// VM again starts from it instead of running Windows Setup. Community registers
// none and always installs.
type InstalledDiskCache interface {
	// Restore fills req.VMDir with a saved install (disk, firmware variables and
	// the files that mark the install as done) and reports true. False means
	// there is nothing to reuse and Windows Setup must run; an error means a saved
	// install exists but could not be used.
	Restore(req InstalledDiskRequest) (restored bool, message string, err error)
	// Wanted reports whether Save would store a new install for req (none saved yet).
	Wanted(req InstalledDiskRequest) bool
	// Save stores the install in req.VMDir. It is called only while the VM is
	// shut down cleanly and must leave req.VMDir startable.
	Save(req InstalledDiskRequest) (message string, err error)
}

var installedDiskCache InstalledDiskCache

// RegisterInstalledDiskCache sets the saved-install store.
func RegisterInstalledDiskCache(c InstalledDiskCache) {
	mu.Lock()
	defer mu.Unlock()
	installedDiskCache = c
}

// GetInstalledDiskCache returns the saved-install store, nil when none is registered.
func GetInstalledDiskCache() InstalledDiskCache {
	mu.RLock()
	defer mu.RUnlock()
	return installedDiskCache
}
