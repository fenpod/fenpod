package env

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

func Get(suffix string) string {
	v := strings.TrimSpace(os.Getenv("FENPOD_" + suffix))
	if v == "" {
		return ""
	}
	return v
}

func Truthy(suffix string) bool {
	v := strings.ToLower(Get(suffix))
	return v == "1" || v == "true" || v == "yes" || v == "on"
}

func DefaultOn(suffix string) bool {
	v := strings.ToLower(Get(suffix))
	if v == "" {
		return true
	}
	return v != "0" && v != "false" && v != "no" && v != "off"
}

func stripOr(suffix, fallback string) string {
	if v := Get(suffix); v != "" {
		return v
	}
	return fallback
}

func ArtifactHTTPEnabled() bool {
	return DefaultOn("ARTIFACT_HTTP")
}

// TransferProbeEnabled gates artifact HTTP /probe/ GET+PUT used by fenpod.transfer-probe.
// Default off; set FENPOD_TRANSFER_PROBE=1 for soak tests.
func TransferProbeEnabled() bool {
	return Truthy("TRANSFER_PROBE")
}

func ArtifactHTTPPort() int {
	raw := stripOr("ARTIFACT_HTTP_PORT", "18765")
	port, err := strconv.Atoi(raw)
	if err != nil || port < 1 || port > 65535 {
		return 18765
	}
	return port
}

func ArtifactHTTPGuestHost() string {
	return stripOr("ARTIFACT_HTTP_GUEST_HOST", "10.0.2.2")
}

func ArtifactHTTPBaseURLLabel() string {
	return "http://" + ArtifactHTTPGuestHost() + ":" + strconv.Itoa(ArtifactHTTPPort()) + "/harness"
}

func GuestHarnessArtifactBase() string {
	for _, key := range []string{
		"FENPOD_GUEST_REPO_ROOT",
		"FENPOD_REPO_ROOT",
		"FENPOD_QEMU_GUEST_REPO_ROOT",
	} {
		v := strings.TrimSpace(os.Getenv(key))
		if v != "" {
			return strings.TrimRight(v, "/\\")
		}
	}
	return ArtifactHTTPBaseURLLabel()
}

func AgentUseTasks() bool {
	v := strings.ToLower(Get("AGENT_USE_TASKS"))
	if v == "" {
		return true
	}
	return v != "0" && v != "false" && v != "no" && v != "off"
}

// AllowDestroy is true when FENPOD_ALLOW_DESTROY or FENPOD_E2E_ALLOW_DESTROY is set.
// Required for Go automate/project-up --from-scratch (same safety gate as e2e wipe).
func AllowDestroy() bool {
	return Truthy("ALLOW_DESTROY") || Truthy("E2E_ALLOW_DESTROY")
}

func AgentTasksFallbackEnabled() bool {
	return false
}

func DefaultVMUser() string {
	if v := strings.TrimSpace(os.Getenv("VM_USER")); v != "" {
		return v
	}
	return "FenpodVm"
}

func DefaultVMName() string {
	if v := strings.TrimSpace(os.Getenv("VM_NAME")); v != "" {
		return v
	}
	switch runtime.GOARCH {
	case "amd64":
		return "fenpod-vm-amd64"
	case "arm64":
		return "fenpod-vm-arm64"
	default:
		return "fenpod-vm"
	}
}

func DefaultVMPassword() string {
	if v := strings.TrimSpace(os.Getenv("VM_PASSWORD")); v != "" {
		return v
	}
	return "FenpodVm!ChangeMe"
}

// DefaultVMHostname honors VM_HOSTNAME (Python fenpod_env.default_vm_hostname).
func DefaultVMHostname() string {
	if v := strings.TrimSpace(os.Getenv("VM_HOSTNAME")); v != "" {
		return v
	}
	return "fenpod-vm.local"
}

func timeoutSecEnv(suffix string, def int) int {
	raw := Get(suffix)
	if raw == "" {
		return def
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n <= 0 {
		return def
	}
	return n
}

func timeoutMsEnv(suffix string, defMs int) int {
	raw := Get(suffix)
	if raw == "" {
		return defMs
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n <= 0 {
		return defMs
	}
	return n
}

// GuestInstallTimeoutMs is the default guest catalog package budget (15 min).
func GuestInstallTimeoutMs() int {
	return timeoutMsEnv("GUEST_INSTALL_TIMEOUT_MS", 900_000)
}

// GuestWaitTimeout is how long automate waits for fenpod-agent /v1/ready after create/boot.
// Matches Python: GUEST_WAIT_MAX_ATTEMPTS × GUEST_WAIT_INTERVAL_SEC (arm64 default ≈ 45 min).
// When /v1/ready reports SetupComplete in progress, wait-guest soft-extends up to
// GuestWaitSetupCompleteMax (default 2h).
func GuestWaitTimeout() time.Duration {
	if sec := timeoutSecEnv("GUEST_WAIT_TIMEOUT_SEC", 0); sec > 0 {
		return time.Duration(sec) * time.Second
	}
	interval := timeoutSecEnv("GUEST_WAIT_INTERVAL_SEC", 30)
	attemptsDef := 60
	if runtime.GOARCH == "arm64" {
		attemptsDef = 90
	}
	attempts := timeoutSecEnv("GUEST_WAIT_MAX_ATTEMPTS", attemptsDef)
	if attempts < 1 {
		attempts = attemptsDef
	}
	if interval < 1 {
		interval = 30
	}
	return time.Duration(attempts*interval) * time.Second
}

// GuestWaitSetupCompleteMax is the absolute ceiling while SetupComplete is in
// progress or the framebuffer still shows Windows installing (default 90m).
// A first boot that is actually progressing finishes well inside this. A
// longer ceiling is how a stuck setup screen turns into a multi-hour wait.
func GuestWaitSetupCompleteMax() time.Duration {
	sec := timeoutSecEnv("GUEST_WAIT_SETUPCOMPLETE_MAX_SEC", 5400)
	if sec < 600 {
		sec = 600
	}
	return time.Duration(sec) * time.Second
}

// GuestWaitStallTimeout is how long the agent may stay unreachable after a first
// health/ready sighting before wait-guest issues a QMP system_reset (default 45s).
func GuestWaitStallTimeout() time.Duration {
	sec := timeoutSecEnv("GUEST_WAIT_STALL_SEC", 45)
	if sec < 5 {
		sec = 5
	}
	return time.Duration(sec) * time.Second
}

// GuestWaitResetMax is the max QMP resets per wait-guest (default 2).
func GuestWaitResetMax() int {
	n := timeoutSecEnv("GUEST_WAIT_RESET_MAX", 2)
	if n < 0 {
		return 0
	}
	return n
}

// GuestWaitResetOnStall enables post-sighting QMP reset recovery (default on).
func GuestWaitResetOnStall() bool {
	return DefaultOn("GUEST_WAIT_RESET_ON_STALL")
}

func GuestURLCatalogItemTimeoutSec() int {
	// Large Sumex validator EXEs routinely need >5m each over slow guest links.
	return timeoutSecEnv("GUEST_URL_CATALOG_ITEM_TIMEOUT_SEC", 600)
}

func GuestURLCatalogDiscoverTimeoutSec() int {
	return timeoutSecEnv("GUEST_URL_CATALOG_DISCOVER_TIMEOUT_SEC", 60)
}

func GuestURLCatalogDownloadTimeoutSec() int {
	// miscValidator ~150MB can take 10–15m on ARM guest NAT; 240s was too tight.
	return timeoutSecEnv("GUEST_URL_CATALOG_DOWNLOAD_TIMEOUT_SEC", 900)
}

func GuestURLCatalogInstallTimeoutSec() int {
	return timeoutSecEnv("GUEST_URL_CATALOG_INSTALL_TIMEOUT_SEC", 300)
}

func GuestURLCatalogScriptBufferSec() int {
	return timeoutSecEnv("GUEST_URL_CATALOG_SCRIPT_BUFFER_SEC", 300)
}

// GuestURLCatalogEnvTimeouts are env vars for Install-GuestUrlCatalog.ps1 (Python parity).
func GuestURLCatalogEnvTimeouts(itemTimeoutSec int) map[string]string {
	if itemTimeoutSec <= 0 {
		itemTimeoutSec = GuestURLCatalogItemTimeoutSec()
	}
	out := map[string]string{
		"FENPOD_GUEST_URL_CATALOG_ITEM_TIMEOUT_SEC":     strconv.Itoa(itemTimeoutSec),
		"FENPOD_GUEST_URL_CATALOG_DISCOVER_TIMEOUT_SEC": strconv.Itoa(GuestURLCatalogDiscoverTimeoutSec()),
		"FENPOD_GUEST_URL_CATALOG_DOWNLOAD_TIMEOUT_SEC": strconv.Itoa(GuestURLCatalogDownloadTimeoutSec()),
		"FENPOD_GUEST_URL_CATALOG_INSTALL_TIMEOUT_SEC":  strconv.Itoa(GuestURLCatalogInstallTimeoutSec()),
	}
	if DefaultOn("HOST_MIRROR") {
		out["FENPOD_ARTIFACT_HTTP_BASE"] = GuestHarnessArtifactBase()
	} else {
		out["FENPOD_HOST_MIRROR"] = "0"
	}
	return out
}

// ResolveGuestScriptTimeoutMs reads install.timeout_ms / timeout_seconds or GuestInstallTimeoutMs.
func ResolveGuestScriptTimeoutMs(install map[string]any) int {
	fallback := GuestInstallTimeoutMs()
	if install == nil {
		return fallback
	}
	switch v := install["timeout_ms"].(type) {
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
		if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil && n > 0 {
			return n
		}
	}
	switch v := install["timeout_seconds"].(type) {
	case int:
		if v > 0 {
			return v * 1000
		}
	case int64:
		if v > 0 {
			return int(v) * 1000
		}
	case float64:
		if v > 0 {
			return int(v * 1000)
		}
	case string:
		if sec, err := strconv.ParseFloat(strings.TrimSpace(v), 64); err == nil && sec > 0 {
			return int(sec * 1000)
		}
	}
	return fallback
}

func stripBareOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv("FENPOD_" + key)); v != "" {
		return v
	}
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func NATRuleName() string {
	return stripBareOr("NAT_RULE_NAME", "fenpod-nat")
}

func ValidatorHostPort() int {
	raw := stripBareOr("VALIDATOR_HOST_PORT", "")
	if raw == "" {
		raw = strings.TrimSpace(os.Getenv("HOST_PORT"))
	}
	if raw == "" {
		raw = "34228"
	}
	port, err := strconv.Atoi(raw)
	if err != nil || port < 1 || port > 65535 {
		return 34228
	}
	return port
}

func ValidatorGuestPort() int {
	raw := stripBareOr("VALIDATOR_GUEST_PORT", "")
	if raw == "" {
		raw = strings.TrimSpace(os.Getenv("GUEST_PORT"))
	}
	if raw == "" {
		raw = "34228"
	}
	port, err := strconv.Atoi(raw)
	if err != nil || port < 1 || port > 65535 {
		return 34228
	}
	return port
}

var (
	provisioningSegmentRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
	provisioningMarkerRe  = regexp.MustCompile(`^\.[A-Za-z0-9_-]{1,63}$`)
)

func ProvisioningDirSegment() string {
	raw := stripOr("PROVISIONING_DIR", "fenpod")
	if !provisioningSegmentRe.MatchString(raw) {
		return "fenpod"
	}
	return raw
}

func ProvisioningMarker() string {
	raw := stripOr("PROVISIONING_MARKER", ".fenpod-provisioning")
	if !provisioningMarkerRe.MatchString(raw) {
		return ".fenpod-provisioning"
	}
	return raw
}

func ProvisioningGuestRootWin() string {
	return `C:\Provisioning\` + ProvisioningDirSegment()
}

func AgentExeName() string {
	return "fenpod-agent.exe"
}

func ProvisioningAllowPartial() bool {
	return Truthy("PROVISIONING_ALLOW_PARTIAL")
}

func SetupCompleteWarnOnly() bool {
	return Truthy("SETUPCOMPLETE_WARN_ONLY")
}

func ApplyHealthGateWarnOnly() bool {
	return Truthy("APPLY_HEALTH_GATE_WARN_ONLY")
}

func GuestCheckpointDisable() bool {
	return Truthy("GUEST_CHECKPOINT_DISABLE")
}

// PlainOutput is true when operators asked for CI/plain text (G4.4).
func PlainOutput() bool {
	if os.Getenv("NO_COLOR") != "" {
		return true
	}
	if Truthy("PLAIN") || Truthy("PLAIN_OUTPUT") {
		return true
	}
	v := strings.ToLower(strings.TrimSpace(os.Getenv("FENPOD_PLAIN_OUTPUT")))
	return v == "1" || v == "true" || v == "yes" || v == "on"
}

func SetupCompletePS1Name() string {
	return "fenpod-setupcomplete.ps1"
}

func AgentBinary() string {
	return strings.TrimSpace(os.Getenv("FENPOD_AGENT_BINARY"))
}

func AgentToken() string {
	return strings.TrimSpace(os.Getenv("FENPOD_AGENT_TOKEN"))
}

func AgentRequired() bool {
	v := strings.ToLower(Get("AGENT_REQUIRED"))
	if v == "" {
		return true
	}
	return v != "0" && v != "false" && v != "no" && v != "off"
}

func AgentHostPort() int {
	raw := Get("AGENT_HOST_PORT")
	if raw == "" {
		return 18080
	}
	port, err := strconv.Atoi(raw)
	if err != nil || port < 1 || port > 65535 {
		return 18080
	}
	return port
}

func AgentNATRuleName() string {
	return "fenpod-agent"
}

func AgentBaseURL(host string, port int) string {
	if host == "" {
		host = "127.0.0.1"
	}
	if port <= 0 {
		port = AgentHostPort()
	}
	return "http://" + host + ":" + strconv.Itoa(port)
}

func ProvisioningISOVolumeLabel() string {
	raw := stripOr("PROVISIONING_ISO_VOLUME", "FENPOD_PROV")
	var b strings.Builder
	for _, r := range raw {
		if (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			b.WriteRune(r)
		}
	}
	safe := b.String()
	if safe == "" {
		return "FENPOD_PROV"
	}
	if len(safe) > 32 {
		return safe[:32]
	}
	return safe
}

func ProvisioningISOFilename() string {
	raw := stripOr("PROVISIONING_ISO_FILENAME", "fenpod-provisioning.iso")
	if !strings.HasSuffix(raw, ".iso") || strings.ContainsAny(raw, `/\`) || raw == "." || raw == ".." {
		return "fenpod-provisioning.iso"
	}
	return raw
}

func envInt(suffix string, def, min int) int {
	raw := Get(suffix)
	if raw == "" {
		return def
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return def
	}
	if n < min {
		return min
	}
	return n
}

// InstallHandoffEnabled pauses the install VM on Windows reboots so install media is
// removed before firmware boots again (FENPOD_QEMU_INSTALL_HANDOFF, default on).
func InstallHandoffEnabled() bool {
	return DefaultOn("QEMU_INSTALL_HANDOFF")
}

// InstallStallTimeout is how long the install disk may stop growing before the agent
// is first seen until wait-guest declares Windows Setup hung (FENPOD_INSTALL_STALL_SEC,
// default 900s, minimum 120s).
func InstallStallTimeout() time.Duration {
	return time.Duration(envInt("INSTALL_STALL_SEC", 900, 120)) * time.Second
}

// KeepFailedVM leaves a VM running after wait-guest fails before the agent was seen
// (FENPOD_KEEP_FAILED_VM=1). Default stops it so a hung firmware/Setup screen does not
// burn host CPU unattended.
func KeepFailedVM() bool {
	return Truthy("KEEP_FAILED_VM")
}

// InstallHandoffHostRecoveryEnabled relaunches disk-only QEMU when warm-reboot defer
// plus a disk plateau say UEFI is stuck on install media (default on).
func InstallHandoffHostRecoveryEnabled() bool {
	return DefaultOn("QEMU_INSTALL_HANDOFF_HOST_RECOVERY")
}

// PostHandoffBootstrapEnabled logs + screenshots when the agent is still down after
// install media handoff (FENPOD_POST_HANDOFF_BOOTSTRAP, default on).
func PostHandoffBootstrapEnabled() bool {
	return DefaultOn("POST_HANDOFF_BOOTSTRAP")
}

func PostHandoffGrace() time.Duration {
	return time.Duration(envInt("POST_HANDOFF_GRACE_SEC", 180, 0)) * time.Second
}

func PostHandoffBootstrapMax() int {
	return envInt("POST_HANDOFF_BOOTSTRAP_MAX", 5, 1)
}

func PostHandoffBootstrapCooldown() time.Duration {
	return time.Duration(envInt("POST_HANDOFF_BOOTSTRAP_COOLDOWN_SEC", 180, 60)) * time.Second
}

// CatalogPlanTimeoutSec is the host's time limit for a whole catalog plan when set
// (FENPOD_CATALOG_PLAN_TIMEOUT_SEC, at least 60); 0 means: work it out from the
// plan's own step limits.
func CatalogPlanTimeoutSec() int {
	if Get("CATALOG_PLAN_TIMEOUT_SEC") == "" {
		return 0
	}
	return envInt("CATALOG_PLAN_TIMEOUT_SEC", 0, 60)
}

// CatalogRebootPasses is how many times catalog-plan may exit 301 before failing.
func CatalogRebootPasses() int {
	return envInt("CATALOG_REBOOT_PASSES", 2, 1)
}

// GuestScriptRebootPasses covers guest_script / agent_task / guest_url_catalog exit 301 loops.
// GuestScriptOnlyPackageIDs returns package IDs from FENPOD_GUEST_SCRIPT_ONLY
// (comma-separated). Empty means apply all guest_script providers from state.
func GuestScriptOnlyPackageIDs() []string {
	raw := strings.TrimSpace(os.Getenv("FENPOD_GUEST_SCRIPT_ONLY"))
	if raw == "" {
		return nil
	}
	var out []string
	for _, p := range strings.Split(raw, ",") {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func GuestScriptRebootPasses() int {
	return envInt("GUEST_SCRIPT_REBOOT_PASSES", 12, 1)
}

// ServicingRebootDrainEnabled soft-reboots the guest when /v1/info quiescence
// reports CBS/WU reboot-pending before (or after a failed) guest_script package.
// Disable with FENPOD_SERVICING_REBOOT_DRAIN=0.
func ServicingRebootDrainEnabled() bool {
	return DefaultOn("SERVICING_REBOOT_DRAIN")
}

// GuestPackageFailureRetries is how many extra attempts to make after a guest
// package fails for a non-reboot reason (truncated zip, transient HTTP, etc.).
// Default 2 → up to 3 total tries. Set FENPOD_GUEST_PACKAGE_FAILURE_RETRIES=0 to disable.
func GuestPackageFailureRetries() int {
	return envInt("GUEST_PACKAGE_FAILURE_RETRIES", 2, 0)
}

// GuestPackageFailureRetryBackoff is the base sleep before a failure retry
// (multiplied by attempt number: 1×, 2×, …).
func GuestPackageFailureRetryBackoff() time.Duration {
	return time.Duration(envInt("GUEST_PACKAGE_FAILURE_RETRY_BACKOFF_SEC", 10, 0)) * time.Second
}

// GuestRebootWaitMaxAttempts × GuestRebootWaitInterval is the post-301 ready budget.
func GuestRebootWaitMaxAttempts() int {
	return envInt("GUEST_REBOOT_WAIT_MAX_ATTEMPTS", 60, 1)
}

func GuestRebootWaitInterval() time.Duration {
	return time.Duration(envInt("GUEST_REBOOT_WAIT_INTERVAL_SEC", 10, 1)) * time.Second
}

func GuestRebootReadyStablePolls() int {
	return envInt("GUEST_REBOOT_READY_STABLE_POLLS", 3, 1)
}

// GuestActivitySignals lets the host decide "safe to restart" and "ready after a
// restart" from what the guest agent reports it is doing (default on). Set
// FENPOD_GUEST_ACTIVITY_SIGNALS=0 to go back to fixed waits.
func GuestActivitySignals() bool {
	return DefaultOn("GUEST_ACTIVITY_SIGNALS")
}

// ServicingUnloadSignal lets "Windows has unloaded its servicing stack" end the
// wait after servicing early (default on). Set FENPOD_SERVICING_UNLOAD_SIGNAL=0
// to always wait the full FENPOD_POST_SETUPCOMPLETE_SERVICING_QUIET_SEC.
func ServicingUnloadSignal() bool {
	return DefaultOn("SERVICING_UNLOAD_SIGNAL")
}

// GuestRebootSignalMinUptime is the least OS uptime before a restarted guest can be
// called ready when it reports activity signals (default 30s).
func GuestRebootSignalMinUptime() time.Duration {
	return time.Duration(envInt("GUEST_REBOOT_SIGNAL_MIN_UPTIME_SEC", 30, 0)) * time.Second
}

// GuestRebootSignalWorkQuiet is how long a restarted guest must report no setup,
// servicing or installer work before it is called ready (default 10s).
func GuestRebootSignalWorkQuiet() time.Duration {
	return time.Duration(envInt("GUEST_REBOOT_SIGNAL_WORK_QUIET_SEC", 10, 0)) * time.Second
}

// GuestRebootFastPoll is the poll pace while a restarted guest is still down, and
// between readiness checks when it reports activity signals (default 3s).
func GuestRebootFastPoll() time.Duration {
	return time.Duration(envInt("GUEST_REBOOT_FAST_POLL_SEC", 3, 1)) * time.Second
}

func GuestRebootMinUptime() time.Duration {
	return time.Duration(envInt("GUEST_REBOOT_MIN_UPTIME_SEC", 120, 0)) * time.Second
}

// ServicingRebootWaitTimeout is the post soft-reboot ready budget when draining
// CBS/WU reboot-pending (optional-feature finalize screens often exceed the
// default catalog reboot wait). Override with FENPOD_SERVICING_REBOOT_WAIT_SEC.
func ServicingRebootWaitTimeout() time.Duration {
	return time.Duration(envInt("SERVICING_REBOOT_WAIT_SEC", 2700, 60)) * time.Second
}

// PostSetupCompleteRebootEnabled is a one-shot host reboot after SetupComplete
// before guest catalog apply (default on). Clears first-boot SCM/WU dirt so the
// agent service comes up cleanly instead of waiting on an accidental WU reboot.
// InstalledDiskCacheEnabled reports whether a registered saved-install store may be
// used (FENPOD_INSTALLED_DISK_CACHE, default on). Off forces Windows Setup to run.
func InstalledDiskCacheEnabled() bool {
	return DefaultOn("INSTALLED_DISK_CACHE")
}

// GuestShutdownTimeout is how long a clean Windows shutdown may take before the
// caller gives up on it (FENPOD_GUEST_SHUTDOWN_TIMEOUT_SEC, default 180s, min 20s).
func GuestShutdownTimeout() time.Duration {
	return time.Duration(envInt("GUEST_SHUTDOWN_TIMEOUT_SEC", 180, 20)) * time.Second
}

func PostSetupCompleteRebootEnabled() bool {
	return DefaultOn("POST_SETUPCOMPLETE_REBOOT")
}

// PostSetupCompleteQuietWait is how long to wait for active guest work to drain
// before issuing the post-SetupComplete reboot (default 10m).
func PostSetupCompleteQuietWait() time.Duration {
	return time.Duration(envInt("POST_SETUPCOMPLETE_QUIET_WAIT_SEC", 600, 30)) * time.Second
}

// PostSetupCompleteMinQuiet is how long quiescence must stay free of active
// work before the reboot is issued (default 30s). Reboot-pending registry
// signals are ignored — those are reasons to reboot, not to wait.
func PostSetupCompleteMinQuiet() time.Duration {
	return time.Duration(envInt("POST_SETUPCOMPLETE_MIN_QUIET_SEC", 30, 0)) * time.Second
}

// PostSetupCompleteServicingQuiet is how long DISM/TiWorker/TrustedInstaller
// must stay gone after they were seen in the same drain (default 3m). A 30s
// gap between servicing bursts is not long enough to reboot.
func PostSetupCompleteServicingQuiet() time.Duration {
	return time.Duration(envInt("POST_SETUPCOMPLETE_SERVICING_QUIET_SEC", 180, 0)) * time.Second
}

// PostSetupCompleteServicingTimeout is how long to keep waiting after
// Windows servicing (DISM, TiWorker, ngen) has been seen. Default 90m, separate
// from the post-reboot ready budget: ngen can run for over an hour, and that
// must not also stretch a dead post-reboot poll. When it elapses with servicing
// still active, the reboot is refused.
func PostSetupCompleteServicingTimeout() time.Duration {
	return time.Duration(envInt("POST_SETUPCOMPLETE_SERVICING_TIMEOUT_SEC", 5400, 1)) * time.Second
}

// PostSetupCompleteRebootSettle is how long the host waits after POST /v1/reboot
// before polling /v1/ready (covers agent delaySeconds + guest drop).
func PostSetupCompleteRebootSettle() time.Duration {
	return time.Duration(envInt("POST_SETUPCOMPLETE_REBOOT_SETTLE_SEC", 8, 0)) * time.Second
}

// PostSetupCompleteRebootHTTPTimeout is the per-attempt HTTP budget for
// POST /v1/reboot during the post-SetupComplete reboot (default 90s).
func PostSetupCompleteRebootHTTPTimeout() time.Duration {
	return time.Duration(envInt("POST_SETUPCOMPLETE_REBOOT_HTTP_TIMEOUT_SEC", 90, 5)) * time.Second
}

// PostSetupCompleteRebootAttempts is how many agent /v1/reboot tries before
// falling back to QMP system_reset (default 3).
func PostSetupCompleteRebootAttempts() int {
	return envInt("POST_SETUPCOMPLETE_REBOOT_ATTEMPTS", 3, 1)
}

// PostSetupCompleteRebootWait is how long /v1/ready may stay down after the
// one-shot SetupComplete reboot (default 30m). A guest that is coming back
// does so in a few minutes. Waiting hours is a failed reboot, not Windows Update.
func PostSetupCompleteRebootWait() time.Duration {
	sec := envInt("POST_SETUPCOMPLETE_REBOOT_WAIT_SEC", 1800, 120)
	return time.Duration(sec) * time.Second
}

// PostSetupCompleteRebootRecoverAfter is how long the agent may stay down after the
// post-SetupComplete reboot before the host cold-restarts the VM once (default 10m;
// 0 disables). A blank console with no agent was fixed by stop/start, not by waiting.
func PostSetupCompleteRebootRecoverAfter() time.Duration {
	sec := envInt("POST_SETUPCOMPLETE_REBOOT_RECOVER_SEC", 600, 0)
	if sec > 0 && sec < 180 {
		sec = 180
	}
	return time.Duration(sec) * time.Second
}

// StagingWriteRetryBudget is how long host PUTs retry on sharing violations / access denied.
func StagingWriteRetryBudget() time.Duration {
	sec := envInt("STAGING_WRITE_RETRY_BUDGET_SEC", 60, 5)
	return time.Duration(sec) * time.Second
}

// FenpodHome is the per-user data directory: FENPOD_HOME, else ~/.fenpod.
func FenpodHome() string {
	if raw := strings.TrimSpace(os.Getenv("FENPOD_HOME")); raw != "" {
		return raw
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ""
	}
	return filepath.Join(home, ".fenpod")
}
