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
