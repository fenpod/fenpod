package projectup

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	coreprogress "github.com/fenpod/fenpod/packages/fenpod-core/progress"
	"github.com/fenpod/fenpod/packages/fenpod/internal/agent"
	"github.com/fenpod/fenpod/packages/fenpod/internal/artifact"
	"github.com/fenpod/fenpod/packages/fenpod/internal/automate"
	"github.com/fenpod/fenpod/packages/fenpod/internal/deployprogress"
	"github.com/fenpod/fenpod/packages/fenpod/internal/env"
	"github.com/fenpod/fenpod/packages/fenpod/internal/executor/apply"
	"github.com/fenpod/fenpod/packages/fenpod/internal/executor/guest"
	"github.com/fenpod/fenpod/packages/fenpod/internal/installcache"
	"github.com/fenpod/fenpod/packages/fenpod/internal/project"
	"github.com/fenpod/fenpod/packages/fenpod/internal/qemu"
	"github.com/fenpod/fenpod/packages/fenpod/internal/scratch"
	"github.com/fenpod/fenpod/packages/fenpod/internal/state"
	"github.com/fenpod/fenpod/packages/fenpod/internal/timing"
)

type Result struct {
	OK             bool               `json:"ok"`
	Status         string             `json:"status"`
	Message        string             `json:"message"`
	Implementation string             `json:"implementation"`
	DryRun         bool               `json:"dry_run"`
	VMOnly         bool               `json:"vm_only"`
	Automate       automate.Result    `json:"automate"`
	ApplyGuest     *apply.ApplyResult `json:"apply_guest,omitempty"`
	StartedAt      string             `json:"started_at"`
	FinishedAt     string             `json:"finished_at,omitempty"`
	// Timings says where the time of this run went, phase by phase.
	Timings []timing.Phase `json:"timings,omitempty"`
	// extraTimings are phases of project up itself, between automate and apply.
	extraTimings []timing.Phase
}

type Options struct {
	DryRun         bool
	VMOnly         bool // skip guest apply
	ApplyGuest     bool
	FromScratch    bool
	ConfirmDestroy bool
	SkipCreate     bool
	ProjectDir     string
	HarnessRoot    string
	VMName         string
	PlanPath       string
	WindowsISO     string
	// NoSavedInstall runs Windows Setup even when a saved install could be reused,
	// and does not save this one.
	NoSavedInstall bool
}

// Run composes automate (+ optional apply --guest). First-time create still fail-closed via automate.
func Run(opts Options) Result {
	started := time.Now()
	res := run(opts)
	res.Timings = withUntimedRest(collectTimings(res), time.Since(started))
	if !opts.DryRun {
		if summary := timing.Format("Where the time went", res.Timings); summary != "" {
			fmt.Fprintln(os.Stderr, summary)
		}
	}
	return res
}

// withUntimedRest adds a last line for time no phase accounts for, so the phases
// add up to how long the command really took.
func withUntimedRest(phases []timing.Phase, wall time.Duration) []timing.Phase {
	if len(phases) == 0 {
		return phases
	}
	rest := wall - timing.Total(phases)
	if rest < time.Second {
		return phases
	}
	return append(phases, timing.Phase{Name: "Everything else", Seconds: float64(rest.Round(100*time.Millisecond)) / float64(time.Second)})
}

// automateStepNames says in plain words what each automate step spends its time on.
var automateStepNames = map[string]string{
	"prerequisites":  "Check this computer",
	"download-image": "Prepare the Windows install media",
	"create-vm":      "Create and start the VM",
	"wait-guest":     "Wait for Windows to be ready",
	"guest-ready":    "Secure the VM after the install",
}

// collectTimings lines up the phases of the whole run in the order they happened.
func collectTimings(res Result) []timing.Phase {
	var out []timing.Phase
	for _, st := range res.Automate.Steps {
		if st.Seconds <= 0 {
			continue
		}
		name := automateStepNames[st.ID]
		if name == "" {
			name = st.Label
		}
		if st.ID == "wait-guest" && res.Automate.FreshInstall {
			name = "Windows Setup until Windows is ready"
		}
		if st.ID == "create-vm" && res.Automate.RestoredInstall {
			name = "Copy the saved Windows install and start the VM"
		}
		if st.ID == "create-vm" && res.Automate.RestoredSoftware {
			name = "Copy the saved VM (Windows and software) and start it"
		}
		out = append(out, timing.Phase{Name: name, Seconds: st.Seconds})
	}
	out = append(out, res.extraTimings...)
	if res.ApplyGuest != nil {
		out = append(out, res.ApplyGuest.Timings...)
	}
	return out
}

func run(opts Options) Result {
	started := time.Now().UTC()
	res := Result{
		Implementation: "go",
		DryRun:         opts.DryRun,
		VMOnly:         opts.VMOnly,
		StartedAt:      started.Format(time.RFC3339),
	}
	var proj *project.Project
	if opts.ProjectDir != "" {
		if p, err := project.LoadForCLI(opts.ProjectDir); err == nil {
			proj = &p
		}
	}
	progressDir := ""
	httpBase := ""
	if proj != nil {
		progressDir = filepath.Join(proj.WorkspaceRoot, ".fenpod", "progress")
	}
	// Keep artifact HTTP up for host→guest deploy progress + catalog/mirror for the
	// whole project-up (including wait-guest once the agent is up).
	if proj != nil && env.ArtifactHTTPEnabled() && !opts.DryRun {
		release, artRes, artErr := artifact.Acquire(artifact.Roots{
			HarnessRoot:   proj.HarnessRoot,
			WorkspaceRoot: proj.WorkspaceRoot,
			ProgressDir:   progressDir,
		})
		if artErr != nil {
			res.OK = false
			res.Status = "artifact_http_error"
			res.Message = artErr.Error()
			res.FinishedAt = time.Now().UTC().Format(time.RFC3339)
			return res
		}
		defer release()
		if artRes.Port > 0 {
			httpBase = fmt.Sprintf("http://127.0.0.1:%d", artRes.Port)
		}
	}
	op := coreprogress.OperationApplyGuest
	if opts.FromScratch {
		op = coreprogress.OperationFromScratch
	}
	pub := deployprogress.New(fmt.Sprintf("project-up-%d", started.Unix()), op, progressDir, httpBase)
	deployprogress.SetActive(pub)
	defer deployprogress.ClearActive()
	// Defers run LIFO: QuiesceForGuest (republish+hold) then ClearActive then
	// artifact release — guest tray can poll the terminal frame before :18765 dies.
	if httpBase != "" {
		deployprogress.GuestReads = artifact.HostProgressReads
		defer deployprogress.QuiesceForGuest(pub)
	}
	if opts.FromScratch {
		// Belt-and-suspenders with automate.destroyForFromScratch: clear before
		// create/apply so a failed destroy or "VM already absent" path cannot
		// leave durable-ok skips for the new guest.
		if proj != nil {
			scratch.ClearFromScratchApplyState(proj)
		}
		pub.BeginPhase(deployprogress.PhaseCreateVM, "creating / wiping VM")
	} else if opts.ApplyGuest && !opts.VMOnly {
		pub.BeginPhase(deployprogress.PhaseCatalogPlan, "preparing guest apply")
	}

	createSpec := qemu.CreateVmSpec{
		VMName:     opts.VMName,
		WindowsISO: opts.WindowsISO,
		RepoRoot:   opts.HarnessRoot,
	}
	if proj != nil {
		// Project [[network.forward]] (billing WebApp/API, Sumex REST, …) must land in
		// launch-spec.json / QEMU hostfwd or host verify cannot reach guest ports.
		createSpec.NATRules = project.ResolveNATRules(*proj)
	}
	if opts.WindowsISO != "" {
		createSpec.InstallISORepacked = false // PrepareForCreate will repack when needed
	}
	if !opts.SkipCreate {
		size, why, sizeErr := ResolveVMSize(proj)
		if sizeErr != nil {
			res.OK = false
			res.Status = "vm_size_error"
			res.Message = sizeErr.Error()
			res.FinishedAt = time.Now().UTC().Format(time.RFC3339)
			return res
		}
		createSpec.CPUs, createSpec.MemoryMB = size.CPUs, size.MemoryMB
		if !opts.DryRun {
			fmt.Fprintf(os.Stderr, "VM size: %d processors, %d MB memory (%s)\n", size.CPUs, size.MemoryMB, why)
		}
	}
	// With a saved-install store, a VM saved with exactly this run's software is
	// the fastest start: work out what that software is before the VM exists.
	softwareFP := ""
	if opts.ApplyGuest && !opts.VMOnly && !opts.DryRun && !opts.NoSavedInstall &&
		installcache.Store() != nil && len(env.GuestScriptOnlyPackageIDs()) == 0 {
		softwareFP = softwareFingerprint(proj, opts.PlanPath)
	}
	auto := automate.Run(automate.Options{
		SoftwareFingerprint: softwareFP,
		DryRun:              opts.DryRun,
		FromScratch:         opts.FromScratch,
		ConfirmDestroy:      opts.ConfirmDestroy,
		SkipCreate:          opts.SkipCreate,
		ProjectDir:          opts.ProjectDir,
		HarnessRoot:         opts.HarnessRoot,
		VMName:              opts.VMName,
		CreateSpec:          createSpec,
		NoSavedInstall:      opts.NoSavedInstall,
	})
	res.Automate = auto
	if !auto.OK {
		pub.Fail(auto.Message)
		res.OK = false
		res.Status = "automate_failed"
		res.Message = auto.Message
		res.FinishedAt = time.Now().UTC().Format(time.RFC3339)
		return res
	}
	if opts.VMOnly || !opts.ApplyGuest {
		// A fresh install is kept for later rebuilds when a saved-install store is
		// registered: only now is the disk known to hold nothing but Windows.
		if auto.FreshInstall && !opts.DryRun && !opts.NoSavedInstall && installcache.Store() != nil {
			if req, ok := installcache.RequestForVMDir(auto.VMDir); ok && installcache.Store().Wanted(req) {
				rec := timing.Start()
				err := saveInstallOptional(auto.VMDir)
				rec.Mark("Save the Windows install for later rebuilds")
				res.extraTimings = append(res.extraTimings, rec.Phases()...)
				if err != nil {
					pub.Fail(err.Error())
					res.OK = false
					res.Status = "post_install_restart_failed"
					res.Message = err.Error()
					res.FinishedAt = time.Now().UTC().Format(time.RFC3339)
					return res
				}
			}
		}
		pub.Complete("VM ready (guest apply not requested)")
		res.OK = true
		if opts.DryRun {
			res.Status = "dry_run"
			res.Message = "project up dry-run (vm-only / no apply-guest)"
		} else {
			res.Status = "vm_ready"
			res.Message = "project up complete (VM path); guest apply not requested"
		}
		res.FinishedAt = time.Now().UTC().Format(time.RFC3339)
		return res
	}

	planPath := opts.PlanPath
	if planPath == "" && proj != nil {
		synced, n, syncErr := guest.SyncGuestCatalogPlan(guest.SyncPlanOptions{
			Project:      proj,
			PreferRemote: true,
		})
		if syncErr != nil {
			pub.Fail(syncErr.Error())
			res.OK = false
			res.Status = "guest_plan_sync_failed"
			res.Message = syncErr.Error()
			res.FinishedAt = time.Now().UTC().Format(time.RFC3339)
			return res
		}
		planPath = synced
		_ = n
	}
	onlyIDs := env.GuestScriptOnlyPackageIDs()
	var guestApply apply.ApplyResult
	if len(onlyIDs) > 0 {
		// Iteration shortcut: skip catalog-plan when targeting specific guest packages.
		guestApply = apply.ApplyResult{OK: true, Status: "noop", Message: "catalog-plan skipped (FENPOD_GUEST_SCRIPT_ONLY)"}
		fmt.Fprintf(os.Stderr, "Skipping catalog-plan (FENPOD_GUEST_SCRIPT_ONLY=%s)\n", strings.Join(onlyIDs, ","))
	} else {
		guestApply = apply.ApplyGuestCatalogPlan(apply.ApplyOptions{
			Project:  proj,
			PlanPath: planPath,
			VMDir:    auto.VMDir,
			DryRun:   opts.DryRun,
			// Only a fresh install of this very run may be kept for rebuilds.
			FreshInstall: auto.FreshInstall && !opts.NoSavedInstall,
		})
	}
	res.ApplyGuest = &guestApply
	if !guestApply.OK {
		pub.Fail(guestApply.Message)
		res.OK = false
		res.Status = "apply_guest_failed"
		res.Message = guestApply.Message
		res.FinishedAt = time.Now().UTC().Format(time.RFC3339)
		return res
	}

	// Keep the VM as it is now, Windows plus the catalog software, for rebuilds
	// that ask for the same software. Only for a VM whose whole history is this
	// run: Windows installed or restored here, then the full plan.
	pristine := auto.FreshInstall || (auto.RestoredInstall && !auto.RestoredSoftware)
	if pristine && !opts.DryRun && !opts.NoSavedInstall && len(onlyIDs) == 0 &&
		guestApply.Status == "guest_ok" && installcache.Store() != nil {
		// softwareFP was worked out before the VM existed: the same value that a
		// rebuild will ask for. A plan given with --plan is fingerprinted as it is.
		if fp := softwareFP; fp != "" {
			rec := timing.Start()
			saved, err := apply.SaveInstalledSoftware(auto.VMDir, fp)
			if saved {
				rec.Mark("Save the VM with its software for later rebuilds")
				guestApply.Timings = append(guestApply.Timings, rec.Phases()...)
			}
			if err != nil {
				pub.Fail(err.Error())
				res.OK = false
				res.Status = "save_software_restart_failed"
				res.Message = err.Error()
				res.FinishedAt = time.Now().UTC().Format(time.RFC3339)
				return res
			}
		}
	}

	// guest_script / agent_task / agent_upgrade / guest_url_catalog (billing-dev bulk)
	if proj != nil {
		pkgs, resolveErr := guest.ResolveStatePackages(proj, "")
		if resolveErr != nil {
			pub.Fail(resolveErr.Error())
			res.OK = false
			res.Status = "guest_scripts_resolve_failed"
			res.Message = resolveErr.Error()
			res.FinishedAt = time.Now().UTC().Format(time.RFC3339)
			return res
		}
		scriptPkgs := guest.FilterGuestScriptPackages(pkgs)
		scriptPkgs = guest.FilterGuestScriptPackagesByID(scriptPkgs, onlyIDs)
		if len(scriptPkgs) > 0 {
			pub.BeginPhase(deployprogress.PhaseGuestPackages, fmt.Sprintf("%d guest package(s)", len(scriptPkgs)))
			scriptRec := timing.Start()
			scriptRes := apply.GuestScriptInstalls(apply.GuestScriptInstallOptions{
				Project:     proj,
				Packages:    scriptPkgs,
				VMDir:       auto.VMDir,
				DryRun:      opts.DryRun,
				RunID:       guestApply.RunID,
				FromScratch: opts.FromScratch,
			})
			scriptRec.Mark("Run the project's own install scripts")
			guestApply.Timings = append(guestApply.Timings, scriptRec.Phases()...)
			if !scriptRes.OK {
				pub.Fail(scriptRes.Message)
				res.ApplyGuest = &scriptRes
				res.OK = false
				res.Status = "apply_guest_scripts_failed"
				res.Message = scriptRes.Message
				res.FinishedAt = time.Now().UTC().Format(time.RFC3339)
				return res
			}
			guestApply.GuestSteps = append(guestApply.GuestSteps, scriptRes.GuestSteps...)
			if scriptRes.Status != "noop" {
				guestApply.Message = guestApply.Message + "; " + scriptRes.Message
				if opts.DryRun {
					guestApply.Status = "dry_run"
				}
			}
			res.ApplyGuest = &guestApply
		}
	}

	res.OK = true
	if opts.DryRun {
		res.Status = "dry_run"
		res.Message = "project up dry-run (automate + apply-guest planned)"
	} else {
		res.Status = "ok"
		res.Message = "project up complete"
	}
	pub.BeginPhase(deployprogress.PhaseVerify, "deploy finished")
	pub.Complete(res.Message)
	res.FinishedAt = time.Now().UTC().Format(time.RFC3339)
	return res
}

func FormatText(res Result) string {
	return fmt.Sprintf("project up %s ok=%v automate=%s", res.Status, res.OK, res.Automate.Status)
}

// softwareFingerprint identifies the software the catalog plan installs ("" when
// that cannot be told: nothing is then kept or reused by software). Without an
// explicit plan it builds the plan from the project, as the apply step does later.
func softwareFingerprint(proj *project.Project, planPath string) string {
	if planPath == "" && proj != nil {
		synced, _, err := guest.SyncGuestCatalogPlan(guest.SyncPlanOptions{Project: proj, PreferRemote: true})
		if err != nil {
			return "" // the apply step reports plan problems
		}
		planPath = synced
	}
	if planPath == "" {
		return ""
	}
	plan, err := apply.LoadGuestCatalogPlanFile(planPath)
	if err != nil {
		return ""
	}
	root := ""
	if proj != nil {
		root = proj.HarnessRoot
	}
	fp, err := guest.SoftwareFingerprint(plan, proj, root)
	if err != nil {
		return ""
	}
	return fp
}

// resourceProfile reads runtime.resource_profile from the project's state file
// ("" when there is no project, no state file or no profile).
// ResolveVMSize returns the processors and memory a project's VM gets: the
// project's runtime.resource_profile reduced to this host, or the default size,
// with FENPOD_VM_CPUS / FENPOD_VM_MEMORY_MB taken as given. Every command that
// creates a VM uses it, so the same project gets the same VM whichever way it is
// built.
func ResolveVMSize(proj *project.Project) (qemu.Sizing, string, error) {
	return qemu.ResolveSizing(qemu.HostSizingInputs(resourceProfile(proj)))
}

func resourceProfile(proj *project.Project) string {
	if proj == nil {
		return ""
	}
	_, doc, err := state.LoadProjectState(*proj, false, "")
	if err != nil || doc == nil {
		return ""
	}
	rt, _ := doc["runtime"].(map[string]any)
	profile, _ := rt["resource_profile"].(string)
	return profile
}

// Seams for saveInstallOptional.
var (
	ensureInstallSave = apply.EnsurePostInstallRestart
	// vmReadyAfterSave checks the VM is up. afterRestart asks for a short stable
	// wait instead of a single poll: the guest was rebooted or restarted and may
	// only be up for a moment during a servicing reboot.
	vmReadyAfterSave = func(vmDir string, afterRestart bool) error {
		c, err := agent.ClientForVMDir(vmDir)
		if err != nil {
			return err
		}
		if afterRestart {
			opts := agent.DefaultWaitReadyAfterRebootOptions()
			if opts.Timeout > 3*time.Minute {
				opts.Timeout = 3 * time.Minute
			}
			if ok, detail := c.WaitReadyAfterRebootStable(opts); !ok {
				return fmt.Errorf("guest agent not ready: %s", detail)
			}
			return nil
		}
		if ok, detail := c.ReadyDetail(15 * time.Second); !ok {
			return fmt.Errorf("guest agent not ready: %s", detail)
		}
		return nil
	}
)

// saveInstallOptional keeps a fresh Windows install for later rebuilds in the
// VM-only path. The save is optional: when it cannot be done before any
// shutdown or restart was issued (servicing still busy) and the VM is running
// and ready, it only warns. It fails when the VM was left stopped, did not come
// back, or was asked to shut down and is still powering off.
func saveInstallOptional(vmDir string) error {
	err := ensureInstallSave(vmDir, true)
	if err == nil {
		return nil
	}
	if errors.Is(err, apply.ErrShutdownUnfinished) {
		// Windows is powering off: the agent may still answer, but the VM is
		// about to stop.
		return err
	}
	if rerr := vmReadyAfterSave(vmDir, errors.Is(err, apply.ErrRestartIssued)); rerr != nil {
		return fmt.Errorf("%w (VM not ready afterwards: %v)", err, rerr)
	}
	fmt.Fprintf(os.Stderr, "WARN: Windows install not saved for later rebuilds: %v (the VM is running and ready)\n", err)
	return nil
}
