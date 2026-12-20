package automate

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod/internal/agent"
	"github.com/fenpod/fenpod/packages/fenpod/internal/deployprogress"
	"github.com/fenpod/fenpod/packages/fenpod/internal/env"
	"github.com/fenpod/fenpod/packages/fenpod/internal/ext"
	"github.com/fenpod/fenpod/packages/fenpod/internal/hardening"
	"github.com/fenpod/fenpod/packages/fenpod/internal/installcache"
	"github.com/fenpod/fenpod/packages/fenpod/internal/observability"
	"github.com/fenpod/fenpod/packages/fenpod/internal/paths"
	"github.com/fenpod/fenpod/packages/fenpod/internal/prefetch"
	"github.com/fenpod/fenpod/packages/fenpod/internal/project"
	"github.com/fenpod/fenpod/packages/fenpod/internal/provision"
	"github.com/fenpod/fenpod/packages/fenpod/internal/qemu"
	"github.com/fenpod/fenpod/packages/fenpod/internal/qemu/handoff"
	"github.com/fenpod/fenpod/packages/fenpod/internal/qemu/phase"
	"github.com/fenpod/fenpod/packages/fenpod/internal/qemu/qmp"
	"github.com/fenpod/fenpod/packages/fenpod/internal/qemu/vminput"
	"github.com/fenpod/fenpod/packages/fenpod/internal/qemu/vmscreenshot"
	"github.com/fenpod/fenpod/packages/fenpod/internal/watchsetup"
)

type StepStatus string

const (
	StepPending StepStatus = "pending"
	StepRunning StepStatus = "running"
	StepOK      StepStatus = "ok"
	StepSkipped StepStatus = "skipped"
	StepFailed  StepStatus = "failed"
)

type Step struct {
	ID      string     `json:"id"`
	Label   string     `json:"label"`
	Status  StepStatus `json:"status"`
	Message string     `json:"message,omitempty"`
	Detail  string     `json:"detail,omitempty"`
	// Seconds is how long the step ran.
	Seconds float64 `json:"seconds,omitempty"`
}

type Result struct {
	OK             bool     `json:"ok"`
	Status         string   `json:"status"`
	Message        string   `json:"message"`
	Implementation string   `json:"implementation"`
	DryRun         bool     `json:"dry_run"`
	VMName         string   `json:"vm_name,omitempty"`
	VMDir          string   `json:"vm_dir,omitempty"`
	Steps          []Step   `json:"steps"`
	Errors         []string `json:"errors,omitempty"`
	Warnings       []string `json:"warnings,omitempty"`
	StartedAt      string   `json:"started_at"`
	FinishedAt     string   `json:"finished_at,omitempty"`
	// FreshInstall: this run created the VM and ran Windows Setup on it.
	FreshInstall bool `json:"fresh_install,omitempty"`
	// RestoredInstall: this run created the VM from a saved Windows install.
	RestoredInstall bool `json:"restored_install,omitempty"`
	// RestoredSoftware: that saved install already held the project's software.
	RestoredSoftware bool `json:"restored_software,omitempty"`
}

type Options struct {
	DryRun           bool
	FromScratch      bool
	ConfirmDestroy   bool // required with --from-scratch unless FENPOD_ALLOW_DESTROY / FENPOD_E2E_ALLOW_DESTROY
	SkipCreate       bool
	ProjectDir       string
	HarnessRoot      string
	VMName           string
	WaitGuestTimeout time.Duration
	// CreateSpec enables first-time create when VM is absent (WindowsISO optional when state has image alias).
	CreateSpec qemu.CreateVmSpec
	// Injectables for tests
	Inspect     func(vmName string) (vmDir string, state qemu.VMState, err error)
	StartVM     func(vmName string) (vmDir string, err error)
	CreateVM    func(spec qemu.CreateVmSpec) (qemu.CreateResult, error)
	DestroyVM   func(vmName string, confirm bool) (qemu.DestroyResult, error)
	GuestReady  func(vmDir string, timeout time.Duration) bool
	GuestHealth func(vmDir string) bool
	// Prerequisites overrides host QEMU/firmware checks (nil = real RequireQEMUPrerequisites).
	Prerequisites func() error
	// ResetVM issues a hard reboot (QMP system_reset). Injected for tests.
	ResetVM func(vmDir string) error
	// SecureGuestBoot ejects/unboots install media after wait-guest ready. Injected for tests.
	SecureGuestBoot func(vmName, vmDir, reason string) error
	// InstallReboot resumes a VM paused at a Windows install reboot (see qemu.ResumeAfterInstallReboot).
	InstallReboot func(vmDir string) (string, error)
	// StopVM stops a VM whose wait-guest failed before the agent was ever reachable.
	StopVM func(vmName string, force bool) error
	// CheckProtocols verifies agent semver + fenpod-core/protocol set (nil → real /v1/info check).
	CheckProtocols func(vmDir string) error
	// Optional clock/sleep hooks for wait-guest stall tests.
	Now   func() time.Time
	Sleep func(time.Duration)
	// NoSavedInstall forces Windows Setup to run even when a saved install exists.
	NoSavedInstall bool
	// SoftwareFingerprint identifies the software this run will install; a VM
	// saved with exactly that software is preferred over Windows alone.
	SoftwareFingerprint string
	// InstalledDisks overrides the registered saved-install store (tests).
	InstalledDisks ext.InstalledDiskCache
}

// DefaultSteps is the automate pipeline skeleton (G4.1 JSON parity surface).
func DefaultSteps() []Step {
	return []Step{
		{ID: "prerequisites", Label: "Host prerequisites", Status: StepPending},
		{ID: "download-image", Label: "Windows ISO / image", Status: StepPending},
		{ID: "create-vm", Label: "Create / start VM", Status: StepPending},
		{ID: "wait-guest", Label: "Wait guest agent ready", Status: StepPending},
		{ID: "guest-ready", Label: "Guest-ready handoff", Status: StepPending},
	}
}

type stepFn func(opts *Options, res *Result) (StepStatus, string, error)

func resolveVMName(opts Options) string {
	if opts.VMName != "" {
		return opts.VMName
	}
	if opts.ProjectDir != "" {
		if proj, err := project.LoadForCLI(opts.ProjectDir); err == nil {
			return project.EffectiveVMName(&proj)
		}
	}
	return env.DefaultVMName()
}

func waitTimeout(opts Options) time.Duration {
	if opts.WaitGuestTimeout > 0 {
		return opts.WaitGuestTimeout
	}
	return env.GuestWaitTimeout()
}

// Run executes the automate pipeline.
// Existing disks are started via StartExistingVM; absent VMs use CreateSpec / CreateVM
// (ISO ensure+repack when needed). --from-scratch destroys only with --confirm or AllowDestroy env.
func Run(opts Options) Result {
	started := time.Now().UTC()
	res := Result{
		Implementation: "go",
		DryRun:         opts.DryRun,
		Steps:          DefaultSteps(),
		StartedAt:      started.Format(time.RFC3339),
		VMName:         resolveVMName(opts),
	}
	opts.VMName = res.VMName
	if opts.FromScratch && !opts.DryRun && !destroyAuthorized(&opts) {
		res.OK = false
		res.Status = "failed"
		res.Message = fmt.Sprintf(
			"--from-scratch requires --confirm or FENPOD_ALLOW_DESTROY=1 (or FENPOD_E2E_ALLOW_DESTROY=1); "+
				"refuses to wipe ~/.fenpod/qemu/%s/",
			opts.VMName,
		)
		res.Errors = []string{res.Message}
		res.FinishedAt = time.Now().UTC().Format(time.RFC3339)
		return res
	}
	if opts.Inspect == nil {
		opts.Inspect = qemu.InspectVM
	}
	if opts.StartVM == nil {
		opts.StartVM = qemu.StartExistingVM
	}
	if opts.CreateVM == nil {
		opts.CreateVM = func(spec qemu.CreateVmSpec) (qemu.CreateResult, error) {
			return qemu.CreateAndLaunchVM(spec, false)
		}
	}
	if opts.DestroyVM == nil {
		opts.DestroyVM = qemu.DestroyVM
	}
	if opts.GuestReady == nil {
		opts.GuestReady = agent.GuestReady
	}
	if opts.GuestHealth == nil {
		opts.GuestHealth = func(vmDir string) bool {
			c, err := agent.ClientForVMDir(vmDir)
			if err != nil {
				return false
			}
			return c.Health(3 * time.Second)
		}
	}
	if opts.ResetVM == nil {
		opts.ResetVM = qemu.ResetVM
	}
	if opts.SecureGuestBoot == nil {
		opts.SecureGuestBoot = qemu.SecureGuestBootAfterReady
	}
	if opts.InstallReboot == nil {
		vmName := opts.VMName
		opts.InstallReboot = func(vmDir string) (string, error) {
			r, err := qemu.ResumeAfterInstallReboot(vmDir, qemu.DiskPath(vmDir, vmName))
			if err != nil && !r.Paused && qmpTransportUnavailable(err) {
				return "", nil // QMP not reachable yet (VM booting); next poll retries.
			}
			return r.Detail, err
		}
	}
	if opts.StopVM == nil {
		opts.StopVM = qemu.StopVM
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if opts.Sleep == nil {
		opts.Sleep = time.Sleep
	}

	runners := map[string]stepFn{
		"prerequisites":  runPrerequisites,
		"download-image": runDownloadImage,
		"create-vm":      runCreateVM,
		"wait-guest":     runWaitGuest,
		"guest-ready":    runGuestReady,
	}
	var errors []string
	for i := range res.Steps {
		step := &res.Steps[i]
		fn := runners[step.ID]
		if fn == nil {
			step.Status = StepFailed
			step.Message = "no runner"
			errors = append(errors, step.ID+": no runner")
			break
		}
		step.Status = StepRunning
		stepStarted := opts.Now()
		st, msg, err := fn(&opts, &res)
		step.Seconds = float64(int64(opts.Now().Sub(stepStarted).Seconds()*10+0.5)) / 10
		step.Status = st
		step.Message = msg
		if err != nil {
			step.Status = StepFailed
			if step.Message == "" {
				step.Message = err.Error()
			}
			errors = append(errors, fmt.Sprintf("%s: %s", step.ID, err.Error()))
			if step.ID == "wait-guest" || step.ID == "guest-ready" {
				emitAutomateGuestDiagnostics(&opts, &res, step.ID)
			}
			break
		}
	}
	res.FinishedAt = time.Now().UTC().Format(time.RFC3339)
	res.Errors = errors
	if len(errors) > 0 {
		res.OK = false
		res.Status = "failed"
		res.Message = errors[0]
		// Persist to ui.log; CLI text mode still renders the failure panel.
		var proj *project.Project
		if opts.ProjectDir != "" {
			if p, err := project.LoadForCLI(opts.ProjectDir); err == nil {
				proj = &p
			}
		}
		observability.AppendUILogLines(opts.HarnessRoot, observability.FormatOperationFailure(observability.FailureReport{
			Headline:             "automate failed: " + res.Message,
			Errors:               errors,
			HarnessRoot:          opts.HarnessRoot,
			Project:              proj,
			IncludeGuestLogHints: true,
		}))
		return res
	}
	res.OK = true
	if opts.DryRun {
		res.Status = "dry_run"
		res.Message = "automate dry-run planned (Go Phase 4)"
	} else {
		res.Status = "ok"
		res.Message = "automate complete (guest-ready)"
	}
	return res
}

func runPrerequisites(opts *Options, res *Result) (StepStatus, string, error) {
	if opts.DryRun {
		return StepOK, "would check host QEMU/firmware prerequisites", nil
	}
	if opts.Prerequisites != nil {
		if err := opts.Prerequisites(); err != nil {
			return StepFailed, "", err
		}
		return StepOK, "host prerequisites ok (injected)", nil
	}
	profile, err := qemu.DetectLaunchProfile()
	if err != nil {
		return StepFailed, "", err
	}
	if err := qemu.RequireQEMUPrerequisites(profile); err != nil {
		return StepFailed, "", err
	}
	return StepOK, fmt.Sprintf("QEMU ok (%s, firmware present)", profile.QEMUBinary), nil
}

func runDownloadImage(opts *Options, res *Result) (StepStatus, string, error) {
	if opts.DryRun {
		return StepSkipped, "would download/ensure Windows ISO", nil
	}
	if opts.SkipCreate && !opts.FromScratch {
		return StepSkipped, "image download skipped (--skip-create)", nil
	}
	vmDir, state, err := opts.Inspect(opts.VMName)
	if err == nil && state != qemu.VMAbsent && !opts.FromScratch {
		_ = vmDir
		return StepSkipped, "image download skipped (existing VM disk)", nil
	}
	msg, err := ensureCreateSpecISO(opts)
	if err != nil {
		// Soft-skip when we will only start an existing disk and have no create path.
		if !opts.FromScratch && opts.CreateSpec.WindowsISO == "" {
			return StepSkipped, "image download deferred (no ISO / image alias yet)", nil
		}
		return StepFailed, "", err
	}
	res.Warnings = append(res.Warnings, msg)
	return StepOK, msg, nil
}

func runCreateVM(opts *Options, res *Result) (StepStatus, string, error) {
	if opts.DryRun {
		return StepSkipped, "would ensure VM running (start existing disk or skip if already up)", nil
	}
	if pub := deployprogress.Active(); pub != nil {
		pub.BeginPhase(deployprogress.PhaseCreateVM, "ensure VM disk / create")
	}
	if opts.FromScratch {
		if err := destroyForFromScratch(opts, res); err != nil {
			return StepFailed, "", err
		}
	}
	vmDir, state, err := opts.Inspect(opts.VMName)
	if err != nil {
		return StepFailed, "", err
	}
	res.VMDir = vmDir

	if opts.SkipCreate && !opts.FromScratch {
		if state == qemu.VMAbsent {
			return StepFailed, "", fmt.Errorf("--skip-create but VM %q is absent", opts.VMName)
		}
		warns := auditExisting(opts, vmDir, state)
		res.Warnings = append(res.Warnings, warns...)
		return StepSkipped, fmt.Sprintf("create-vm skipped (state=%s); %d audit warning(s)", state, len(warns)), nil
	}

	switch state {
	case qemu.VMRunning:
		if opts.FromScratch {
			return StepFailed, "", fmt.Errorf("from-scratch destroy left VM running unexpectedly")
		}
		warns := auditExisting(opts, vmDir, state)
		res.Warnings = append(res.Warnings, warns...)
		return StepOK, fmt.Sprintf("VM already running (%s)", vmDir), nil
	case qemu.VMPoweroff:
		if opts.FromScratch {
			return StepFailed, "", fmt.Errorf("from-scratch destroy left VM disk unexpectedly")
		}
		startedDir, err := opts.StartVM(opts.VMName)
		if err != nil {
			return StepFailed, "", err
		}
		res.VMDir = startedDir
		return StepOK, fmt.Sprintf("started existing VM from disk (%s)", startedDir), nil
	default:
		if opts.CreateSpec.WindowsISO == "" || !opts.CreateSpec.InstallISORepacked {
			if _, err := ensureCreateSpecISO(opts); err != nil {
				return StepFailed, "", fmt.Errorf(
					"VM %q has no installed disk and ISO prepare failed: %w",
					opts.VMName, err,
				)
			}
		}
		spec := opts.CreateSpec
		if spec.VMName == "" {
			spec.VMName = opts.VMName
		}
		restored, withSoftware, msg, err := restoreSavedInstall(opts, spec, vmDir)
		if err != nil {
			return StepFailed, "", err
		}
		if restored {
			res.RestoredInstall = true
			res.RestoredSoftware = withSoftware
			return StepOK, msg, nil
		}
		created, err := opts.CreateVM(spec)
		if err != nil {
			return StepFailed, "", err
		}
		res.VMDir = created.VMDir
		res.FreshInstall = true
		// download-image may have written agent-token before --from-scratch destroy; restore it.
		if err := restoreAgentTokenAfterCreate(created.VMDir); err != nil {
			return StepFailed, "", err
		}
		startHostPrefetch(opts)
		return StepOK, created.Message, nil
	}
}

// Injected for tests.
var (
	savedInstallWriteSpec    = qemu.WriteLaunchSpec
	savedInstallMintGen      = qemu.MintGuestGen
	savedInstallMarkGuest    = qemu.MarkGuestInstalled
	savedInstallConfirmDisk  = qemu.ConfirmDiskOnlyHandoff
	savedInstallMarkGone     = qemu.MarkInstallMediaGone
	savedInstallRebootAction = qemu.RestoreNormalRebootAction
)

// restoreSavedInstall builds the VM from a saved Windows install instead of running
// Windows Setup, when a store is registered and holds one for exactly this install
// (same Windows media, answer file, first-boot files, disk size and firmware).
// restored=false means Setup must run and vmDir holds no disk. An error means the
// saved install was put in place but the VM could not be started from it.
func restoreSavedInstall(opts *Options, spec qemu.CreateVmSpec, vmDir string) (restored, withSoftware bool, msg string, err error) {
	// A VM saved with this project's software comes first; Windows alone is the
	// fallback, and Windows Setup the last resort.
	if sw := strings.TrimSpace(opts.SoftwareFingerprint); sw != "" {
		restored, msg, err = restoreSavedInstallLevel(opts, spec, vmDir, sw)
		if restored || err != nil {
			return restored, restored, msg, err
		}
	}
	restored, msg, err = restoreSavedInstallLevel(opts, spec, vmDir, "")
	return restored, false, msg, err
}

func restoreSavedInstallLevel(opts *Options, spec qemu.CreateVmSpec, vmDir, software string) (restored bool, msg string, err error) {
	if opts.NoSavedInstall {
		return false, "", nil
	}
	store := opts.InstalledDisks
	if store == nil {
		store = installcache.Store()
	}
	if store == nil {
		return false, "", nil
	}
	req, ok := installcache.RequestFor(spec, vmDir)
	if !ok {
		if software == "" { // asked last: say it once
			fmt.Fprintln(os.Stderr, "Saved installs are not used for this VM: Fenpod cannot tell exactly what it is built from")
		}
		return false, "", nil
	}
	req.SoftwareFingerprint = software
	got, detail, rerr := store.Restore(req)
	if rerr != nil || !got {
		if rerr != nil && software != "" {
			fmt.Fprintf(os.Stderr, "Saved VM with software not used (%v)\n", rerr)
		} else if rerr != nil {
			fmt.Fprintf(os.Stderr, "Saved Windows install not used (%v): running Windows Setup\n", rerr)
		}
		// Setup needs an empty slot: no half-restored disk may stay behind.
		_ = os.Remove(req.DiskPath)
		return false, "", nil
	}
	fmt.Fprintln(os.Stderr, detail)
	// From here the VM is an installed Windows: record how to start it, give it a
	// new generation and its agent token, and never show it the install media.
	if err := savedInstallWriteSpec(vmDir, spec); err != nil {
		return false, "", fmt.Errorf("saved install: write launch spec: %w", err)
	}
	if _, err := savedInstallMintGen(vmDir); err != nil {
		return false, "", fmt.Errorf("saved install: mint guest-gen: %w", err)
	}
	if err := provision.WriteAgentToken(vmDir, req.AgentToken); err != nil {
		return false, "", fmt.Errorf("saved install: write agent token: %w", err)
	}
	if _, err := savedInstallMarkGuest(spec.VMName); err != nil {
		return false, "", fmt.Errorf("saved install: mark guest installed: %w", err)
	}
	startedDir, err := opts.StartVM(spec.VMName)
	if err != nil {
		return false, "", fmt.Errorf("start VM from the saved Windows install: %w (set FENPOD_INSTALLED_DISK_CACHE=0 to reinstall)", err)
	}
	if startedDir != "" {
		vmDir = startedDir
	}
	if err := savedInstallConfirmDisk(vmDir); err != nil {
		return false, "", fmt.Errorf("saved install: VM is not booting from its disk only: %w", err)
	}
	if err := savedInstallMarkGone(vmDir, "saved-install"); err != nil {
		return false, "", err
	}
	if err := savedInstallRebootAction(vmDir); err != nil {
		fmt.Fprintf(os.Stderr, "WARN: restore reboot action after saved-install start: %v\n", err)
	}
	startHostPrefetch(opts)
	return true, detail + " — started from disk, Windows Setup skipped", nil
}

func restoreAgentTokenAfterCreate(vmDir string) error {
	if vmDir == "" {
		return nil
	}
	hostToken := filepath.Join(vmDir, ".fenpod", "agent-token.txt")
	if raw, err := os.ReadFile(hostToken); err == nil && strings.TrimSpace(string(raw)) != "" {
		return nil
	}
	stagingToken := ""
	if root, err := paths.ResolveHarnessRoot(""); err == nil {
		stagingToken = filepath.Join(root, paths.WindowsVMRelpath(), "cache", "provisioning-iso-staging", "token.txt")
	}
	if stagingToken != "" {
		if raw, err := os.ReadFile(stagingToken); err == nil {
			tok := strings.TrimSpace(string(raw))
			if tok != "" {
				return provision.WriteAgentToken(vmDir, tok)
			}
		}
	}
	_, err := provision.EnsureAgentToken(vmDir)
	return err
}

func startHostPrefetch(opts *Options) {
	if opts == nil || opts.DryRun {
		return
	}
	var proj *project.Project
	if opts.ProjectDir != "" {
		if p, err := project.LoadForCLI(opts.ProjectDir); err == nil {
			proj = &p
		}
	}
	po, ok := prefetch.ForProject(proj, opts.HarnessRoot)
	if !ok {
		return
	}
	prefetch.StartBackground(po)
}

func emitAutomateGuestDiagnostics(opts *Options, res *Result, stepID string) {
	if opts == nil || res == nil || opts.DryRun {
		return
	}
	var proj *project.Project
	if opts.ProjectDir != "" {
		if p, err := project.LoadForCLI(opts.ProjectDir); err == nil {
			proj = &p
		}
	}
	fb := observability.EmitGuestFailureDiagnostics(
		"automate "+stepID, nil, res.VMDir, proj, opts.HarnessRoot,
	)
	res.Warnings = append(res.Warnings, observability.FormatGuestFeedbackHints(fb)...)
	if fb.DiagnosticPath != "" {
		observability.AppendUILog(opts.HarnessRoot, "Diagnostics saved: "+fb.DiagnosticPath)
	}
}

func auditExisting(opts *Options, vmDir string, state qemu.VMState) []string {
	ping := false
	if state == qemu.VMRunning && opts.GuestHealth != nil {
		ping = opts.GuestHealth(vmDir)
	}
	isoReady := false
	var isoCurrent *bool
	if opts.HarnessRoot != "" {
		prov := filepath.Join(opts.HarnessRoot, "packages", "windows-vm", "cache", "fenpod-provisioning.iso")
		// Prefer per-vm cache if present
		cand := filepath.Join(vmDir, "cache", "fenpod-provisioning.iso")
		if st, err := os.Stat(cand); err == nil && !st.IsDir() {
			prov = cand
			isoReady = true
		} else if st, err := os.Stat(prov); err == nil && !st.IsDir() {
			isoReady = true
		}
		if isoReady {
			windowsVM := filepath.Join(opts.HarnessRoot, "packages", "windows-vm")
			cur := provision.ProvisioningISOIsCurrent(prov, windowsVM, opts.HarnessRoot, vmDir)
			isoCurrent = &cur
		}
	}
	return hardening.AuditExistingVMDeployment(hardening.DeploymentSnapshot{
		VMExists:               state != qemu.VMAbsent,
		VMRunning:              state == qemu.VMRunning,
		VMState:                string(state),
		ProvisioningISOReady:   isoReady,
		ProvisioningISOCurrent: isoCurrent,
		ProvisioningEmbedded:   provisioningEmbedded(vmDir),
		GuestPingOK:            &ping,
	})
}

// provisioningEmbedded reports whether the VM's launch spec says the provisioning
// payload travelled inside the repacked install ISO.
func provisioningEmbedded(vmDir string) bool {
	if vmDir == "" {
		return false
	}
	spec, err := qemu.LoadCreateVmSpec(vmDir)
	return err == nil && spec.ProvisioningEmbeddedInInstallISO
}

func runWaitGuest(opts *Options, res *Result) (StepStatus, string, error) {
	if opts.DryRun {
		return StepSkipped, "would wait for fenpod-agent /v1/ready", nil
	}
	vmDir := res.VMDir
	if vmDir == "" {
		d, _, err := opts.Inspect(opts.VMName)
		if err != nil {
			return StepFailed, "", err
		}
		vmDir = d
		res.VMDir = vmDir
	}
	timeout := waitTimeout(*opts)
	if pub := deployprogress.Active(); pub != nil {
		pub.BeginPhase(deployprogress.PhaseWaitGuest, fmt.Sprintf("waiting for guest agent (timeout %s)", timeout.Round(time.Second)))
	}
	logWait := func(format string, args ...any) {
		msg := fmt.Sprintf(format, args...)
		fmt.Fprintln(os.Stderr, msg)
		if opts.HarnessRoot != "" {
			observability.AppendUILog(opts.HarnessRoot, msg)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var eventListener *qmp.Listener
	bindQMPEvents := func() <-chan qmp.Event {
		if eventListener != nil {
			eventListener.Close()
			eventListener = nil
		}
		// Linux amd64 only (no-op elsewhere); safe after disk-only relaunch too.
		qemu.MaybeRTCResetReinjection(vmDir)
		l, err := qmp.Listen(ctx, qemu.EventSocketPath(vmDir))
		if err != nil {
			logWait("wait-guest: QMP event listener unavailable: %v (polling only)", err)
			return nil
		}
		eventListener = l
		logWait("wait-guest: QMP event listener on %s", qemu.EventSocketPath(vmDir))
		return l.Events
	}
	defer func() {
		if eventListener != nil {
			eventListener.Close()
		}
	}()
	qmpEvents := bindQMPEvents()
	// One recovery strategy per wait so it may keep state (visual caches) between polls.
	stallRecovery := qemu.NewInstallStallRecovery()
	msg, err := waitGuestLoop(waitGuestConfig{
		VMDir:            vmDir,
		Timeout:          timeout,
		Stall:            env.GuestWaitStallTimeout(),
		ResetMax:         env.GuestWaitResetMax(),
		ResetOnStall:     env.GuestWaitResetOnStall(),
		PollInterval:     2 * time.Second,
		ProgressEvery:    time.Minute,
		SetupCompleteMax: env.GuestWaitSetupCompleteMax(),
		Ready:            opts.GuestReady,
		Health:           opts.GuestHealth,
		Reset:            opts.ResetVM,
		BeforeReset: func(d string) error {
			return ensureInstallMediaNonBootableForReset(d, "wait-guest-agent-stall")
		},
		Now:             opts.Now,
		Sleep:           opts.Sleep,
		QMPEvents:       qmpEvents,
		RebindQMPEvents: bindQMPEvents,
		RunState: func(d string) string {
			st, err := qemu.QueryRunState(d)
			if err != nil {
				return ""
			}
			return st
		},
		ReadyDetail: func(d string) string {
			c, err := agent.ClientForVMDir(d)
			if err != nil {
				return err.Error()
			}
			_, detail := c.ReadyDetail(3 * time.Second)
			if info := c.Info(3 * time.Second); info != nil {
				q := agent.QuiescenceFromInfo(info)
				if !q.Quiet {
					parts := append([]string{}, q.Busy...)
					parts = append(parts, q.Detail...)
					if len(parts) > 0 {
						extra := strings.Join(parts, "; ")
						if detail == "" {
							detail = extra
						} else {
							detail = detail + "; " + extra
						}
					}
				}
			}
			return detail
		},
		Log: logWait,
		OnProgress: func(elapsed time.Duration, health, ready bool, detail string) {
			if pub := deployprogress.Active(); pub != nil {
				budget := timeout
				if budget <= 0 {
					budget = 45 * time.Minute
				}
				msg := fmt.Sprintf("wait-guest elapsed=%s health=%v ready=%v", elapsed.Round(time.Second), health, ready)
				if detail != "" {
					msg = msg + " — " + detail
				}
				pub.TickWait(elapsed, budget, msg)
			}
			captureWaitGuestScreenshot(vmDir, fmt.Sprintf("wait-guest-%dm", int(elapsed.Minutes())), logWait)
		},
		VisualInspect: func(d, reason string) visualVerdict {
			return classifyWaitGuestVisual(d, reason, logWait)
		},
		InstallReboot: opts.InstallReboot,
		DiskBytes: func(d string) int64 {
			return qemu.DiskAllocatedBytes(qemu.DiskPath(d, opts.VMName))
		},
		DiskIOBytes: func(d string) int64 {
			st, err := qemu.QuerySystemDiskStats(d)
			if err != nil {
				// -1 = probe gap; stall detector must not mix file-size into wr_bytes series.
				return -1
			}
			return st.WrBytes
		},
		InstallStall: env.InstallStallTimeout(),
		// Media non-bootable (eject/unboot), not guest-installed alone — stall must stay
		// armed while the ISO can still reclaim UEFI boot.
		InstallHandedOff: qemu.InstallMediaNonBootable,
		FirmwareTail: func(d string) []string {
			return qemu.FirmwareSerialTail(d, 15)
		},
		HostRecover: func(d string, visual *handoff.VisualPolicy) (string, error) {
			guestUp := handoff.GuestHandoffSafePushed(d)
			if !guestUp && opts.GuestReady != nil {
				guestUp = opts.GuestReady(d, 2*time.Second)
			}
			ropts := qemu.RecoverOpts{GuestLikelyRunning: guestUp, Visual: visual}
			if phase.ClassifierEnabled() {
				ropts.ClassifyVisual = func() *handoff.VisualPolicy {
					v := classifyWaitGuestVisual(d, "host-recover", logWait)
					if v.Phase == phase.PhaseUnknown {
						return nil
					}
					vp := phase.HandoffPolicyForPhase(v.Phase).ToHandoffVisual()
					vp.Confidence = v.Confidence
					vp.Phase = string(v.Phase)
					vp.ObservedAt = time.Now()
					return &vp
				}
			}
			if c, err := agent.ClientForVMDir(d); err == nil {
				if info := c.Info(2 * time.Second); info != nil {
					raw, _ := info.Raw["quiescence"].(map[string]any)
					if ok, detail := handoff.GuestQuiescenceVerdict(raw, handoff.QuietMinSec()); ok {
						ropts.Quiescent = &handoff.Quiescent{OK: true, Detail: detail}
						ropts.GuestLikelyRunning = true
					}
				}
			}
			return stallRecovery.Recover(d, qemu.DiskPath(d, opts.VMName), ropts)
		},
		PostHandoffWarn: func(d string) {
			warnPostHandoffBootstrap(d, logWait, captureWaitGuestScreenshot)
		},
		ActivityLine: func(d string) string {
			return watchsetup.Snapshot(watchsetup.Options{VMDir: d, ProbeGuest: false}).FormatLine()
		},
	})
	// Host mirror fills (Sumex EXEs, toolchain) can take minutes; 5s left apply cold.
	prefetch.Join(120)
	if err != nil {
		stopVMAfterFailedWait(opts, vmDir, logWait)
		return StepFailed, "", err
	}
	// Prevent later WU/catalog reboots from landing on UEFI "Start boot option" with install USB.
	if err := opts.SecureGuestBoot(opts.VMName, vmDir, "wait-guest-ready"); err != nil {
		logWait("wait-guest: secure boot after ready failed: %v", err)
		return StepFailed, msg, fmt.Errorf("guest ready but secure boot handoff failed: %w", err)
	}
	logWait("wait-guest: install media secured (guest-installed + eject) so reboots stay on disk")
	return StepOK, msg, nil
}

// stopVMAfterFailedWait fails closed: a VM whose agent never answered is sitting on a
// firmware or Setup screen and would otherwise spin host CPU unattended.
func stopVMAfterFailedWait(opts *Options, vmDir string, logFn func(string, ...any)) {
	if opts.GuestHealth != nil && opts.GuestHealth(vmDir) {
		logFn("wait-guest: agent is reachable — leaving VM %s running for inspection", opts.VMName)
		return
	}
	if env.KeepFailedVM() {
		logFn("wait-guest: FENPOD_KEEP_FAILED_VM=1 — leaving VM %s running (vm-screenshot / stop-vm when done)", opts.VMName)
		return
	}
	captureWaitGuestScreenshot(vmDir, "wait-guest-failed", logFn)
	if opts.StopVM == nil {
		return
	}
	if err := opts.StopVM(opts.VMName, false); err != nil {
		logFn("wait-guest: stop VM %s after failure: %v", opts.VMName, err)
		return
	}
	logFn("wait-guest: stopped VM %s (agent never reachable). Keep it running next time with FENPOD_KEEP_FAILED_VM=1", opts.VMName)
}

func captureWaitGuestScreenshot(vmDir, label string, logFn func(string, ...any)) {
	if vmDir == "" || logFn == nil {
		return
	}
	sock := vmscreenshot.MonitorSocket(vmDir)
	_ = vminput.MovePointer(sock, 380, 280, 800, 600)
	_ = vminput.MovePointer(sock, 420, 320, 800, 600)
	time.Sleep(200 * time.Millisecond)
	res := vmscreenshot.Capture(vmDir, label, false, "")
	if !res.OK {
		logFn("wait-guest screenshot %s failed: %s", label, res.Detail)
		return
	}
	logFn("wait-guest screenshot %s -> %s", label, res.PNGPath)
}

func runGuestReady(opts *Options, res *Result) (StepStatus, string, error) {
	if opts.DryRun {
		return StepOK, "would mark guest-ready", nil
	}
	vmDir := res.VMDir
	if vmDir == "" {
		return StepSkipped, "no vm dir", nil
	}
	ready := handoff.GuestHandoffSafePushed(vmDir) || opts.GuestReady(vmDir, 5*time.Second)
	if !ready {
		return StepFailed, "", fmt.Errorf("guest not ready at final check")
	}
	check := opts.CheckProtocols
	if check == nil {
		check = checkGuestProtocols
	}
	if err := check(vmDir); err != nil {
		return StepFailed, "", err
	}
	if handoff.GuestHandoffSafePushed(vmDir) {
		return StepOK, "guest handoff-safe signal present; protocols ok", nil
	}
	return StepOK, "guest /v1/ready ok (no handoff-safe JSONL yet); protocols ok", nil
}

func checkGuestProtocols(vmDir string) error {
	c, err := agent.ClientForVMDir(vmDir)
	if err != nil {
		return fmt.Errorf("guest protocol check: %w", err)
	}
	return c.CheckGuestProtocols(12 * time.Second)
}

func qmpTransportUnavailable(err error) bool {
	if err == nil {
		return false
	}
	low := strings.ToLower(err.Error())
	return strings.Contains(low, "not reachable") ||
		strings.Contains(low, "timed out") ||
		strings.Contains(low, "connection refused") ||
		strings.Contains(low, "no such file")
}
