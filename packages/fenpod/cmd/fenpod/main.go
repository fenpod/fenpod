package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	corecatalog "github.com/fenpod/fenpod/packages/fenpod-core/catalog"
	"github.com/fenpod/fenpod/packages/fenpod-core/edition"
	"github.com/fenpod/fenpod/packages/fenpod-core/license"
	"github.com/fenpod/fenpod/packages/fenpod/internal/agent"
	"github.com/fenpod/fenpod/packages/fenpod/internal/agentui"
	"github.com/fenpod/fenpod/packages/fenpod/internal/agentupgrade"
	"github.com/fenpod/fenpod/packages/fenpod/internal/artifact"
	"github.com/fenpod/fenpod/packages/fenpod/internal/automate"
	"github.com/fenpod/fenpod/packages/fenpod/internal/catalog"
	"github.com/fenpod/fenpod/packages/fenpod/internal/env"
	"github.com/fenpod/fenpod/packages/fenpod/internal/executor/apply"
	"github.com/fenpod/fenpod/packages/fenpod/internal/executor/guest"
	"github.com/fenpod/fenpod/packages/fenpod/internal/ext"
	"github.com/fenpod/fenpod/packages/fenpod/internal/guestlogs"
	"github.com/fenpod/fenpod/packages/fenpod/internal/hostcheck"
	"github.com/fenpod/fenpod/packages/fenpod/internal/hostdetect"
	"github.com/fenpod/fenpod/packages/fenpod/internal/hostinstall"
	"github.com/fenpod/fenpod/packages/fenpod/internal/hostlegal"
	"github.com/fenpod/fenpod/packages/fenpod/internal/imagedl"
	"github.com/fenpod/fenpod/packages/fenpod/internal/installiso"
	"github.com/fenpod/fenpod/packages/fenpod/internal/inventory"
	"github.com/fenpod/fenpod/packages/fenpod/internal/jsonq"
	_ "github.com/fenpod/fenpod/packages/fenpod/internal/legacymigrate" // one-time ~/.winbox move at start-up
	"github.com/fenpod/fenpod/packages/fenpod/internal/maintenance"
	"github.com/fenpod/fenpod/packages/fenpod/internal/manual"
	"github.com/fenpod/fenpod/packages/fenpod/internal/observability"
	"github.com/fenpod/fenpod/packages/fenpod/internal/paths"
	"github.com/fenpod/fenpod/packages/fenpod/internal/project"
	"github.com/fenpod/fenpod/packages/fenpod/internal/projectup"
	"github.com/fenpod/fenpod/packages/fenpod/internal/provision"
	"github.com/fenpod/fenpod/packages/fenpod/internal/qemu"
	"github.com/fenpod/fenpod/packages/fenpod/internal/qemu/repack"
	"github.com/fenpod/fenpod/packages/fenpod/internal/quickstart"
	"github.com/fenpod/fenpod/packages/fenpod/internal/resume"
	"github.com/fenpod/fenpod/packages/fenpod/internal/scratch"
	"github.com/fenpod/fenpod/packages/fenpod/internal/state"
	"github.com/fenpod/fenpod/packages/fenpod/internal/trust"
	"github.com/fenpod/fenpod/packages/fenpod/internal/tui"
	"github.com/fenpod/fenpod/packages/fenpod/internal/unattend"
	"github.com/fenpod/fenpod/packages/fenpod/internal/vmstop"
	"github.com/fenpod/fenpod/packages/fenpod/internal/watchsetup"
)

// version is overridden at release time: -ldflags "-X main.version=<tag without v>".
var version = "0.1.2"

// vmTarget holds optional --vm-name / --project for CLI VM resolution.
type vmTarget struct {
	name       string
	projectDir string
}

func (t *vmTarget) resolve() string {
	return project.ResolveVMName(t.name, t.projectDir)
}

// handleVMTargetFlag consumes --vm-name / --project (advances *i). handled=false if unrelated.
func handleVMTargetFlag(a string, args []string, i *int, t *vmTarget) (handled bool, err error) {
	switch {
	case a == "--vm-name":
		if *i+1 >= len(args) {
			return true, fmt.Errorf("--vm-name requires a name")
		}
		*i++
		t.name = args[*i]
		return true, nil
	case strings.HasPrefix(a, "--vm-name="):
		t.name = strings.TrimPrefix(a, "--vm-name=")
		return true, nil
	case a == "--project" || a == "-C":
		if *i+1 >= len(args) {
			return true, fmt.Errorf("--project requires a path")
		}
		*i++
		t.projectDir = args[*i]
		return true, nil
	default:
		return false, nil
	}
}

func registeredCommands() []string {
	return []string{
		"version", "help", "doctor", "setup-host", "quickstart", "paths", "json", "validate-powershell", "agent-gate-checklist", "catalog", "catalog-plan",
		"state", "validate-state", "plan-state", "project", "trust", "search",
		"build-provisioning-iso", "apply", "automate", "project-up",
		"create-vm", "destroy-vm", "start-vm", "stop-vm", "list-vms", "vm-status",
		"check-guest", "guest-boot-diag", "guest-logs", "guest-inventory", "guest-service", "guest-provision-check",
		"guest-install-state", "guest-probe", "guest-recipe", "guest-tools", "enable-rdp",
		"guest-agent", "watch-setup", "resume", "diagnose", "mark-install-complete", "image",
		"update", "upgrade", "manual", "host", "unattend", "install-phase",
		"cache", "apply-state", "vm-screenshot", "vm-input", "license",
		"remote", "sumex-staging", "tardoc-validate",
	}
}

func main() {
	installHostInterruptGuard()
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: fenpod <command>")
		fmt.Fprintln(os.Stderr, "try: fenpod help")
		os.Exit(2)
	}
	var err error
	cmdName := os.Args[1]
	// Extension verbs (Pro) take precedence when registered, --help included
	// (the extension prints its own help); generic help covers the rest.
	if wantsGenericHelp(os.Args[1:]) {
		// "fenpod project up --help" → the "project-up" entry when there is one.
		if len(os.Args) > 3 && !isHelpFlag(os.Args[2]) {
			if d, ok := lookupCommandDoc(cmdName + "-" + os.Args[2]); ok {
				printCommandHelp(os.Stdout, d)
				return
			}
		}
		if d, ok := lookupCommandDoc(cmdName); ok {
			printCommandHelp(os.Stdout, d)
			return
		}
	}
	if h, ok := ext.LookupHostCLI(cmdName); ok {
		err = h(os.Args[2:])
		if err != nil && firstArgIsHelp(os.Args[2:]) {
			// The extension has no help of its own: use the built-in one.
			if d, ok := lookupCommandDoc(cmdName); ok {
				printCommandHelp(os.Stdout, d)
				return
			}
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, err.Error())
			os.Exit(1)
		}
		return
	}
	switch cmdName {
	case "version":
		err = cmdVersion(os.Args[2:])
	case "validate-powershell":
		err = cmdValidatePowershell(os.Args[2:])
	case "agent-gate-checklist":
		err = cmdAgentGateChecklist(os.Args[2:])
	case "json":
		if jerr := jsonq.Run(os.Args[2:], os.Stdin, os.Stdout); jerr == jsonq.ErrFalse {
			os.Exit(1)
		} else {
			err = jerr
		}
	case "help", "--help", "-h":
		err = cmdHelp(os.Args[2:])
	case "catalog-plan":
		err = cmdCatalogPlan(os.Args[2:])
	case "doctor":
		err = cmdDoctor(os.Args[2:])
	case "setup-host":
		err = cmdSetupHost(os.Args[2:])
	case "quickstart":
		err = cmdQuickstart(os.Args[2:])
	case "catalog":
		err = cmdCatalog(os.Args[2:])
	case "search":
		err = cmdSearch(os.Args[2:])
	case "paths":
		err = cmdPaths(os.Args[2:])
	case "state":
		err = cmdState(os.Args[2:])
	case "validate-state":
		err = cmdState(append([]string{"validate"}, os.Args[2:]...))
	case "plan-state":
		err = cmdState(append([]string{"plan"}, os.Args[2:]...))
	case "project":
		err = cmdProject(os.Args[2:])
	case "trust":
		err = cmdTrust(os.Args[2:])
	case "build-provisioning-iso":
		err = cmdBuildProvisioningISO(os.Args[2:])
	case "apply", "apply-state":
		err = cmdApply(os.Args[2:])
	case "automate":
		err = cmdAutomate(os.Args[2:])
	case "project-up":
		err = cmdProjectUp(os.Args[2:])
	case "license":
		err = cmdLicense(os.Args[2:])
	case "cache":
		err = fmt.Errorf("%s", proRequiredMsg("fenpod cache (host network mirror)"))
	case "remote":
		err = fmt.Errorf("%s", proRequiredMsg("fenpod remote (managed Windows host)"))
	case "sumex-staging":
		err = fmt.Errorf("%s", proRequiredMsg("fenpod sumex-staging"))
	case "tardoc-validate":
		err = fmt.Errorf("%s", proRequiredMsg("fenpod tardoc-validate"))
	case "vm-screenshot":
		err = cmdVMScreenshot(os.Args[2:])
	case "vm-input":
		err = fmt.Errorf("%s", proRequiredMsg("fenpod vm-input"))
	case "guest-install-state":
		err = cmdGuestInstallState(os.Args[2:])
	case "guest-probe":
		err = cmdGuestProbe(os.Args[2:])
	case "guest-recipe":
		err = cmdGuestRecipe(os.Args[2:])
	case "guest-tools":
		err = cmdGuestTools(os.Args[2:])
	case "create-vm":
		err = cmdCreateVM(os.Args[2:])
	case "destroy-vm":
		err = cmdDestroyVM(os.Args[2:])
	case "start-vm":
		err = cmdStartVM(os.Args[2:])
	case "stop-vm":
		err = cmdStopVM(os.Args[2:])
	case "vm-status":
		err = cmdVMStatus(os.Args[2:])
	case "check-guest":
		err = cmdCheckGuest(os.Args[2:])
	case "guest-boot-diag":
		err = cmdGuestBootDiag(os.Args[2:])
	case "resume":
		err = cmdResume(os.Args[2:])
	case "diagnose":
		err = errors.New(proRequiredMsg("fenpod diagnose (install diagnostics)"))
	case "mark-install-complete":
		err = cmdMarkInstallComplete(os.Args[2:])
	case "guest-provision-check":
		err = cmdGuestProvisionCheck(os.Args[2:])
	case "enable-rdp":
		err = cmdEnableRDP(os.Args[2:])
	case "guest-agent":
		err = cmdGuestAgent(os.Args[2:])
	case "watch-setup":
		err = cmdWatchSetup(os.Args[2:])
	case "guest-logs":
		err = cmdGuestLogs(os.Args[2:])
	case "guest-inventory":
		err = cmdGuestInventory(os.Args[2:])
	case "guest-service":
		err = cmdGuestService(os.Args[2:])
	case "list-vms":
		err = cmdListVMs(os.Args[2:])
	case "image":
		err = cmdImage(os.Args[2:])
	case "update":
		err = cmdUpdate(os.Args[2:])
	case "upgrade":
		err = cmdUpgrade(os.Args[2:])
	case "manual":
		err = cmdManual(os.Args[2:])
	case "host":
		err = cmdHost(os.Args[2:])
	case "unattend":
		err = cmdUnattend(os.Args[2:])
	case "install-phase":
		err = errors.New(proRequiredMsg("fenpod install-phase"))
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n", os.Args[1])
		fmt.Fprintln(os.Stderr, "try: fenpod help")
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
}

// installHostInterruptGuard suppresses durable-ok recording on SIGINT/SIGTERM so an
// interrupted apply cannot leave a partial package marked skippable across a guest wipe.
func installHostInterruptGuard() {
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, os.Interrupt, syscall.SIGTERM)
	go func() {
		sig := <-ch
		// Close a visible browser opened by `image download --interactive` (no orphan Chrome/profile).
		imagedl.CloseInteractiveBrowsers()
		scratch.BlockDurableRecording(sig.String())
		// Stop what the guest is doing for this command (an install in progress):
		// otherwise it runs on unwatched and the next attempt collides with it.
		if n := agent.CancelInFlightJobs(5 * time.Second); n > 0 {
			fmt.Fprintln(os.Stderr, "\nInterrupted: the running install in the VM was stopped.")
		}
		os.Exit(130)
	}()
}

func cmdCatalogPlan(args []string) error {
	if len(args) < 2 || args[0] != "validate" {
		return fmt.Errorf("usage: fenpod catalog-plan validate <plan.json>")
	}
	raw, err := os.ReadFile(args[1])
	if err != nil {
		return err
	}
	var plan corecatalog.Plan
	if err := json.Unmarshal(raw, &plan); err != nil {
		return fmt.Errorf("parse plan: %w", err)
	}
	if err := corecatalog.ValidatePlan(plan); err != nil {
		return err
	}
	fmt.Println("ok")
	return nil
}

func cmdDoctor(args []string) error {
	format := "text"
	skipQEMU := false
	fromScratch := false
	vmName := ""
	projectDir := ""
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--format":
			if i+1 >= len(args) {
				return fmt.Errorf("--format requires json or text")
			}
			i++
			format = args[i]
		case a == "--format=json":
			format = "json"
		case a == "--format=text":
			format = "text"
		case a == "--skip-qemu-check":
			skipQEMU = true
		case a == "--from-scratch":
			fromScratch = true
		case a == "--vm-name":
			if i+1 >= len(args) {
				return fmt.Errorf("--vm-name requires a name")
			}
			i++
			vmName = args[i]
		case a == "--project" || a == "-C":
			if i+1 >= len(args) {
				return fmt.Errorf("--project requires a path")
			}
			i++
			projectDir = args[i]
		default:
			return fmt.Errorf("unknown flag %s", a)
		}
	}
	rep := hostcheck.Run(hostcheck.Options{SkipQEMU: skipQEMU})
	editionPolicy := map[string]any{
		"edition":    edition.Get(),
		"pro_binary": edition.ProBinary(),
	}
	if h := ext.GetInstallHandoff(); h != nil {
		editionPolicy["install_handoff"] = h.Name()
	}
	if s := ext.GetScratchResume(); s != nil {
		editionPolicy["scratch_resume"] = s.Name()
		editionPolicy["scratch_rich"] = s.RichResume()
	}
	if p := ext.GetProvisioningPolicy(); p != nil {
		editionPolicy["provisioning_policy"] = p.Name()
		editionPolicy["setupcomplete_fail_closed"] = p.FailClosed()
	}
	report := map[string]any{
		"implementation": "go",
		"ok":             rep.OK,
		"edition":        editionPolicy,
		"host": map[string]any{
			"cli":  version,
			"os":   rep.HostOS,
			"arch": rep.HostArch,
		},
		"qemu": map[string]any{
			"skipped": skipQEMU,
		},
		"windows_image": map[string]any{},
		"catalog":       map[string]any{},
		"project":       map[string]any{},
		"checks":        rep.Checks,
		"harness_root":  rep.HarnessRoot,
		"next_steps":    rep.NextSteps,
		"errors":        rep.Errors,
	}
	for _, c := range rep.Checks {
		switch c.ID {
		case "qemu":
			report["qemu"] = map[string]any{"skipped": c.Skipped, "ok": c.OK, "detail": c.Detail}
		case "catalog":
			report["catalog"] = map[string]any{"ok": c.OK, "detail": c.Detail}
		case "image_manifest", "manifest_images":
			report["windows_image"] = map[string]any{"ok": c.OK, "detail": c.Detail, "id": c.ID}
		}
	}
	if fromScratch {
		if projectDir == "" {
			projectDir = "."
		}
		var proj *project.Project
		if loaded, lerr := project.LoadForCLI(projectDir); lerr == nil {
			proj = &loaded
		}
		vmName = project.ResolveVMName(vmName, projectDir)
		vmDir, err := paths.QemuVMDir(vmName)
		if err != nil {
			return err
		}
		fs := scratch.RunFromScratchDoctorChecks(scratch.FromScratchDoctorOptions{
			Project: proj, VMDir: vmDir,
		})
		fs["vm_name"] = vmName
		report["from_scratch"] = fs
		for _, w := range asStringSlice(fs["warnings"]) {
			fmt.Fprintln(os.Stderr, "warning:", w)
		}
	}
	switch format {
	case "json":
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(report); err != nil {
			return err
		}
		if !rep.OK {
			return fmt.Errorf("doctor failed")
		}
		return nil
	case "text":
		fmt.Printf("fenpod doctor (go %s) ok=%v\n", version, rep.OK)
		for _, c := range rep.Checks {
			status := "ok"
			if c.Skipped {
				status = "skip"
			} else if !c.OK {
				status = "fail"
			}
			fmt.Printf("  [%s] %s %s\n", status, c.ID, c.Detail)
		}
		if fs, ok := report["from_scratch"].(map[string]any); ok {
			fmt.Println("from-scratch:")
			if raw, err := json.MarshalIndent(fs, "  ", "  "); err == nil {
				fmt.Printf("  %s\n", raw)
			}
		}
		if !rep.OK {
			return fmt.Errorf("doctor failed")
		}
		return nil
	default:
		return fmt.Errorf("unknown --format %s (want json or text)", format)
	}
}

func asStringSlice(v any) []string {
	switch x := v.(type) {
	case []string:
		return x
	case []any:
		out := make([]string, 0, len(x))
		for _, e := range x {
			if s, ok := e.(string); ok {
				out = append(out, s)
			}
		}
		return out
	default:
		return nil
	}
}

func cmdSetupHost(args []string) error {
	format := "json"
	skipQEMU := false
	strict := false
	install := false
	dryRun := false
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--skip-qemu-check":
			skipQEMU = true
		case a == "--strict":
			strict = true
		case a == "--install":
			install = true
		case a == "--dry-run":
			dryRun = true
		case a == "--format":
			if i+1 >= len(args) {
				return fmt.Errorf("--format requires json or text")
			}
			i++
			format = args[i]
		case a == "--format=json":
			format = "json"
		case a == "--format=text":
			format = "text"
		default:
			return fmt.Errorf("unknown flag %s", a)
		}
	}
	var installResult *hostinstall.Result
	if install {
		res, err := hostinstall.InstallMissingHostTools(hostinstall.HostToolsOptions{
			SkipQEMU: skipQEMU,
			LookPath: execLookPath,
		}, hostinstall.Options{DryRun: dryRun})
		installResult = &res
		if err != nil {
			return err
		}
		if !res.OK {
			return fmt.Errorf("setup-host --install: %s", res.Message)
		}
	}
	rep := hostcheck.Run(hostcheck.Options{SkipQEMU: skipQEMU, Strict: strict})
	payload := map[string]any{
		"ok": rep.OK, "implementation": "go",
		"harness_root": rep.HarnessRoot, "host_os": rep.HostOS, "host_arch": rep.HostArch,
		"checks": rep.Checks, "next_steps": rep.NextSteps, "errors": rep.Errors,
	}
	if installResult != nil {
		payload["install"] = installResult
	}
	if format == "text" {
		fmt.Printf("setup-host ok=%v harness=%s\n", rep.OK, rep.HarnessRoot)
		if installResult != nil {
			fmt.Printf("  install: %s (%s)\n", installResult.Status, installResult.Message)
		}
		for _, c := range rep.Checks {
			status := "ok"
			if c.Skipped {
				status = "skip"
			} else if !c.OK {
				status = "fail"
			}
			fmt.Printf("  [%s] %s %s\n", status, c.ID, c.Detail)
		}
		fmt.Println("next:")
		for _, s := range rep.NextSteps {
			fmt.Printf("  • %s\n", s)
		}
		if !rep.OK {
			return fmt.Errorf("setup-host failed")
		}
		return nil
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(payload); err != nil {
		return err
	}
	if !rep.OK {
		return fmt.Errorf("setup-host failed")
	}
	return nil
}

var execLookPath = exec.LookPath

func cmdQuickstart(args []string) error {
	format := "json"
	opts := quickstart.Options{
		Workspace:   ".",
		Yes:         false,
		SkipVM:      true,
		Interactive: true,
	}
	goalRaw := ""
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--yes" || a == "-y":
			opts.Yes = true
			opts.Interactive = false
		case a == "--force":
			opts.Force = true
		case a == "--new-project":
			opts.NewProject = true
		case a == "--skip-host-tools":
			opts.SkipHostTools = true
		case a == "--skip-vm":
			opts.SkipVM = true
		case a == "--run-up" || a == "--from-scratch":
			opts.RunUp = true
		case a == "--no-interactive":
			opts.Interactive = false
		case a == "--goal" || a == "--template":
			if i+1 >= len(args) {
				return fmt.Errorf("%s requires dev-minimal|example-workload|state-only", a)
			}
			i++
			goalRaw = args[i]
		case a == "--name":
			if i+1 >= len(args) {
				return fmt.Errorf("--name requires a display name")
			}
			i++
			opts.DisplayName = args[i]
		case a == "--workspace-id" || a == "--id":
			if i+1 >= len(args) {
				return fmt.Errorf("%s requires a slug", a)
			}
			i++
			opts.WorkspaceID = args[i]
		case a == "--format":
			if i+1 >= len(args) {
				return fmt.Errorf("--format requires json or text")
			}
			i++
			format = args[i]
		case a == "--format=json":
			format = "json"
		case a == "--format=text":
			format = "text"
		case !strings.HasPrefix(a, "-"):
			opts.Workspace = a
		default:
			return fmt.Errorf("unknown flag %s\nusage: fenpod quickstart [DIR] [--goal dev-minimal] [--yes] [--new-project] [--force]", a)
		}
	}
	if goalRaw != "" {
		g, err := quickstart.ParseGoal(goalRaw)
		if err != nil {
			return err
		}
		opts.Goal = g
	}
	res, err := quickstart.Run(opts)
	if err != nil {
		return err
	}
	if format == "text" {
		fmt.Println(res.Message)
		fmt.Printf("  workspace: %s\n", res.Workspace)
		fmt.Printf("  toml: %s (wrote=%v)\n", res.TOMLPath, res.WroteTOML)
		fmt.Printf("  state: %s (wrote=%v)\n", res.StatePath, res.WroteState)
		fmt.Println("next:")
		for _, s := range res.NextSteps {
			fmt.Printf("  • %s\n", s)
		}
		return nil
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(res)
}

func cmdCatalog(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: fenpod catalog validate|validate-url-manifest|list|fetch|update|search|show|resolve|download|source|sign|refresh-publish")
	}
	switch args[0] {
	case "validate":
		return cmdCatalogValidate(args[1:])
	case "validate-url-manifest":
		return cmdCatalogValidateURLManifest(args[1:])
	case "list":
		return cmdCatalogList(args[1:])
	case "fetch":
		return cmdCatalogFetch(args[1:])
	case "update":
		return cmdCatalogUpdate(args[1:])
	case "search":
		return cmdSearch(append([]string{"--catalog-only"}, args[1:]...))
	case "show":
		return cmdCatalogShow(args[1:])
	case "resolve":
		return cmdCatalogResolve(args[1:])
	case "download":
		return cmdCatalogDownload(args[1:])
	case "source":
		return cmdCatalogSource(args[1:])
	case "sign":
		return maintainerCLI("catalog sign", args[1:])
	case "refresh-publish":
		return maintainerCLI("catalog refresh-publish", args[1:])
	default:
		return fmt.Errorf("usage: fenpod catalog validate|validate-url-manifest|list|fetch|update|search|show|resolve|download|source|sign|refresh-publish")
	}
}

// maintainerCLI runs a catalog publishing command provided by an extension.
// Community verifies catalog signatures but does not ship the signing tools.
func maintainerCLI(verb string, args []string) error {
	if h, ok := ext.LookupHostCLI(verb); ok {
		return h(args)
	}
	return fmt.Errorf("fenpod %s is a maintainer tool and is not part of this build (catalog signatures are still verified)", verb)
}

func cmdCatalogSource(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: fenpod catalog source list|add|remove|enable|disable|refresh")
	}
	switch args[0] {
	case "list":
		return cmdCatalogSourceList(args[1:])
	case "add":
		return cmdCatalogSourceAdd(args[1:])
	case "remove":
		return cmdCatalogSourceRemove(args[1:])
	case "enable":
		return cmdCatalogSourceSetEnabled(args[1:], true)
	case "disable":
		return cmdCatalogSourceSetEnabled(args[1:], false)
	case "refresh":
		return cmdCatalogSourceRefresh(args[1:])
	default:
		return fmt.Errorf("usage: fenpod catalog source list|add|remove|enable|disable|refresh")
	}
}

func catalogSourceRegistryPath(useProject bool, workspace string) (string, error) {
	if useProject {
		if workspace == "" {
			workspace = "."
		}
		abs, err := filepath.Abs(workspace)
		if err != nil {
			return "", err
		}
		return catalog.ProjectSourcesPath(abs), nil
	}
	return catalog.UserSourcesPath(), nil
}

func cmdCatalogSourceList(args []string) error {
	format := "text"
	workspace := ""
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--format":
			if i+1 >= len(args) {
				return fmt.Errorf("--format requires text or json")
			}
			i++
			format = args[i]
		case a == "--format=json":
			format = "json"
		case a == "--format=text":
			format = "text"
		case a == "--workspace":
			if i+1 >= len(args) {
				return fmt.Errorf("--workspace requires a path")
			}
			i++
			workspace = args[i]
		case !strings.HasPrefix(a, "-"):
			workspace = a
		default:
			return fmt.Errorf("unknown flag %s", a)
		}
	}
	if workspace == "" {
		if proj, err := project.LoadForCLI("."); err == nil {
			workspace = proj.WorkspaceRoot
		}
	}
	reg, err := catalog.CollectSources(workspace, nil, true, true)
	if err != nil {
		return err
	}
	if format == "json" {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(map[string]any{"ok": true, "implementation": "go", "sources": reg.Sources})
	}
	fmt.Println(catalog.FormatSourcesListText(reg))
	return nil
}

func cmdCatalogSourceAdd(args []string) error {
	useProject := false
	priority := 10
	comment := ""
	sigURL := ""
	requireSig := false
	var keyIDs []string
	workspace := "."
	var positionals []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--project":
			useProject = true
		case a == "--priority":
			if i+1 >= len(args) {
				return fmt.Errorf("--priority requires an int")
			}
			i++
			n, err := strconv.Atoi(args[i])
			if err != nil {
				return fmt.Errorf("--priority: %w", err)
			}
			priority = n
		case a == "--comment":
			if i+1 >= len(args) {
				return fmt.Errorf("--comment requires a value")
			}
			i++
			comment = args[i]
		case a == "--signature-url":
			if i+1 >= len(args) {
				return fmt.Errorf("--signature-url requires a value")
			}
			i++
			sigURL = args[i]
		case a == "--require-signature":
			requireSig = true
		case a == "--trusted-key-id":
			if i+1 >= len(args) {
				return fmt.Errorf("--trusted-key-id requires a value")
			}
			i++
			keyIDs = append(keyIDs, args[i])
		case a == "--workspace":
			if i+1 >= len(args) {
				return fmt.Errorf("--workspace requires a path")
			}
			i++
			workspace = args[i]
		case strings.HasPrefix(a, "-"):
			return fmt.Errorf("unknown flag %s\nusage: fenpod catalog source add <name> <url|path> [--project] [--priority N]", a)
		default:
			positionals = append(positionals, a)
		}
	}
	if len(positionals) < 2 {
		return fmt.Errorf("usage: fenpod catalog source add <name> <url|path> [--project] [--priority N]")
	}
	name, loc := positionals[0], strings.TrimSpace(positionals[1])
	src := catalog.Source{
		Name: name, Priority: priority, Comment: comment, SignatureURL: sigURL,
		RequireSignature: requireSig, TrustedKeyIDs: keyIDs, Enabled: true,
	}
	if strings.HasPrefix(loc, "http://") || strings.HasPrefix(loc, "https://") {
		src.URL = loc
	} else {
		src.Path = loc
	}
	path, err := catalogSourceRegistryPath(useProject, workspace)
	if err != nil {
		return err
	}
	if err := catalog.UpsertSource(path, src); err != nil {
		return err
	}
	fmt.Printf("Added source %q → %s\n", name, path)
	return nil
}

func cmdCatalogSourceRemove(args []string) error {
	useProject := false
	workspace := "."
	name := ""
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--project":
			useProject = true
		case a == "--workspace":
			if i+1 >= len(args) {
				return fmt.Errorf("--workspace requires a path")
			}
			i++
			workspace = args[i]
		case strings.HasPrefix(a, "-"):
			return fmt.Errorf("unknown flag %s", a)
		default:
			name = a
		}
	}
	if name == "" {
		return fmt.Errorf("usage: fenpod catalog source remove <name> [--project]")
	}
	path, err := catalogSourceRegistryPath(useProject, workspace)
	if err != nil {
		return err
	}
	if err := catalog.RemoveSource(path, name); err != nil {
		return err
	}
	fmt.Printf("Removed source %q from %s\n", name, path)
	return nil
}

func cmdCatalogSourceSetEnabled(args []string, enabled bool) error {
	useProject := false
	workspace := "."
	name := ""
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--project":
			useProject = true
		case a == "--workspace":
			if i+1 >= len(args) {
				return fmt.Errorf("--workspace requires a path")
			}
			i++
			workspace = args[i]
		case strings.HasPrefix(a, "-"):
			return fmt.Errorf("unknown flag %s", a)
		default:
			name = a
		}
	}
	if name == "" {
		action := "enable"
		if !enabled {
			action = "disable"
		}
		return fmt.Errorf("usage: fenpod catalog source %s <name> [--project]", action)
	}
	path, err := catalogSourceRegistryPath(useProject, workspace)
	if err != nil {
		return err
	}
	if err := catalog.SetSourceEnabled(path, name, enabled); err != nil {
		return err
	}
	flag := "enabled"
	if !enabled {
		flag = "disabled"
	}
	fmt.Printf("Source %q %s\n", name, flag)
	return nil
}

func cmdCatalogSourceRefresh(args []string) error {
	workspace := ""
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--workspace":
			if i+1 >= len(args) {
				return fmt.Errorf("--workspace requires a path")
			}
			i++
			workspace = args[i]
		case !strings.HasPrefix(a, "-"):
			workspace = a
		default:
			return fmt.Errorf("unknown flag %s", a)
		}
	}
	root, err := paths.ResolveHarnessRoot("")
	if err != nil {
		return err
	}
	if workspace == "" {
		if proj, err := project.LoadForCLI("."); err == nil {
			workspace = proj.WorkspaceRoot
		}
	}
	reg, err := catalog.CollectSources(workspace, nil, true, true)
	if err != nil {
		return err
	}
	ok, errs := catalog.RefreshAllSources(reg, root, workspace)
	for _, pair := range ok {
		fmt.Printf("ok %s: %s\n", pair[0], pair[1])
	}
	for _, e := range errs {
		fmt.Fprintf(os.Stderr, "error: %s\n", e)
	}
	if len(errs) > 0 {
		return fmt.Errorf("%d source(s) failed to refresh", len(errs))
	}
	return nil
}

func loadLocalCatalog() (map[string]any, string, error) {
	root, err := paths.ResolveHarnessRoot("")
	if err != nil {
		return nil, "", err
	}
	cat, err := catalog.LoadMergedCatalog(catalog.LoadMergedOptions{
		Repo:         root,
		PreferRemote: true,
	})
	if err != nil {
		return nil, "", err
	}
	return cat, root, nil
}

func cmdCatalogShow(args []string) error {
	format := "json"
	name := ""
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--format":
			if i+1 >= len(args) {
				return fmt.Errorf("--format requires json or text")
			}
			i++
			format = args[i]
		case a == "--format=json":
			format = "json"
		case a == "--format=text":
			format = "text"
		case a == "--local-catalog":
			// always local for Go path today
		case !strings.HasPrefix(a, "-"):
			name = a
		default:
			return fmt.Errorf("unknown flag %s\nusage: fenpod catalog show <name> [--format json|text]", a)
		}
	}
	if strings.TrimSpace(name) == "" {
		return fmt.Errorf("usage: fenpod catalog show <name> [--format json|text]")
	}
	cat, root, err := loadLocalCatalog()
	if err != nil {
		return err
	}
	imx, err := catalog.LoadImageManifestIndex(paths.ImageManifestPath(root))
	if err != nil {
		return err
	}
	index := catalog.BuildCatalogIndex(cat, imx)
	key := catalog.NormalizeKey(name)
	if rows, ok := index["windows_images"].([]any); ok {
		for _, raw := range rows {
			row, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			if catalog.NormalizeKey(fmt.Sprint(row["alias"])) == key {
				if format == "text" {
					fmt.Printf("windows alias: %s\n", row["alias"])
					if d := fmt.Sprint(row["description"]); d != "" && d != "<nil>" {
						fmt.Printf("  %s\n", d)
					}
					fmt.Printf("  state: windows.install.image: %s\n", row["alias"])
					return nil
				}
				enc := json.NewEncoder(os.Stdout)
				enc.SetIndent("", "  ")
				return enc.Encode(map[string]any{
					"ok": true, "implementation": "go", "kind": "windows", "entry": row,
				})
			}
		}
	}
	if rows, ok := index["packages"].([]any); ok {
		for _, raw := range rows {
			row, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			rid := catalog.NormalizeKey(fmt.Sprint(row["id"]))
			match := rid == key
			if aliases, ok := row["aliases"].([]any); ok {
				for _, a := range aliases {
					if catalog.NormalizeKey(fmt.Sprint(a)) == key {
						match = true
						break
					}
				}
			}
			if !match {
				continue
			}
			if format == "text" {
				fmt.Printf("package: %s\n", row["id"])
				if d := fmt.Sprint(row["display_name"]); d != "" && d != "<nil>" {
					fmt.Printf("  %s\n", d)
				}
				fmt.Printf("  provider: %v\n", row["provider"])
				fmt.Printf("  install: %v\n", row["install_spec_example"])
				return nil
			}
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			return enc.Encode(map[string]any{
				"ok": true, "implementation": "go", "kind": "packages", "entry": row,
			})
		}
	}
	// Bundles: by id, or as search prints them ("bundle:<id>").
	bundleKey := catalog.NormalizeKey(strings.TrimPrefix(strings.TrimSpace(name), "bundle:"))
	if rows, ok := index["bundles"].([]any); ok {
		for _, raw := range rows {
			row, ok := raw.(map[string]any)
			if !ok || catalog.NormalizeKey(fmt.Sprint(row["id"])) != bundleKey {
				continue
			}
			if format == "text" {
				fmt.Printf("bundle: %s\n", row["id"])
				if d := fmt.Sprint(row["description"]); d != "" && d != "<nil>" {
					fmt.Printf("  %s\n", d)
				}
				if expands, ok := row["expands_to"].([]any); ok && len(expands) > 0 {
					parts := make([]string, 0, len(expands))
					for _, e := range expands {
						parts = append(parts, fmt.Sprint(e))
					}
					fmt.Printf("  installs: %s\n", strings.Join(parts, ", "))
				}
				fmt.Printf("  install: %v\n", row["install_spec"])
				return nil
			}
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			return enc.Encode(map[string]any{
				"ok": true, "implementation": "go", "kind": "bundles", "entry": row,
			})
		}
	}
	return fmt.Errorf("not in catalog: %q (try: fenpod catalog list / fenpod search)", name)
}

func cmdCatalogDownload(args []string) error {
	format := "json"
	force := false
	dryRun := false
	fromState := ""
	projectDir := ""
	var specs []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--format":
			if i+1 >= len(args) {
				return fmt.Errorf("--format requires json or text")
			}
			i++
			format = args[i]
		case a == "--format=json":
			format = "json"
		case a == "--format=text":
			format = "text"
		case a == "--force":
			force = true
		case a == "--dry-run":
			dryRun = true
		case a == "--from-state":
			if i+1 >= len(args) {
				return fmt.Errorf("--from-state requires a path")
			}
			i++
			fromState = args[i]
		case a == "--project" || a == "-C":
			if i+1 >= len(args) {
				return fmt.Errorf("--project requires a path")
			}
			i++
			projectDir = args[i]
		case a == "--local-catalog":
			// always local today
		case !strings.HasPrefix(a, "-"):
			specs = append(specs, a)
		default:
			return fmt.Errorf("unknown flag %s\nusage: fenpod catalog download [specs…] [--from-state FILE] [--project DIR] [--force] [--dry-run]", a)
		}
	}
	var proj *project.Project
	if projectDir != "" {
		loaded, err := project.LoadForCLI(projectDir)
		if err != nil {
			return err
		}
		proj = &loaded
		if fromState == "" {
			fromState = state.ResolveStatePath(loaded)
		}
	}
	var mergePaths []string
	if fromState != "" {
		doc, err := state.LoadDocument(fromState)
		if err != nil {
			return err
		}
		specs = append(specs, catalog.CollectInstallSpecStrings(doc)...)
		mergePaths = append(mergePaths, state.CatalogMergePathsFromDoc(doc, fromState)...)
	}
	if proj != nil {
		mergePaths = append(append([]string{}, proj.CatalogMergePaths...), mergePaths...)
	}
	if len(specs) == 0 {
		return fmt.Errorf("usage: fenpod catalog download [specs…] [--from-state FILE] [--project DIR] [--force] [--dry-run]")
	}
	root, err := paths.ResolveHarnessRoot("")
	if err != nil {
		return err
	}
	if proj != nil && proj.HarnessRoot != "" {
		root = proj.HarnessRoot
	}
	workspace := ""
	if proj != nil {
		workspace = proj.WorkspaceRoot
	}
	cat, err := catalog.LoadMergedCatalog(catalog.LoadMergedOptions{
		Repo: root, Workspace: workspace, ExtraPaths: mergePaths, PreferRemote: true,
	})
	if err != nil {
		return err
	}
	out, err := catalog.DownloadArtifacts(catalog.DownloadOptions{
		Repo: root, Specs: specs, Catalog: cat, Force: force, DryRun: dryRun,
		Platform: catalog.HostPlatformFromRaw(runtime.GOOS, runtime.GOARCH),
	})
	if format == "text" {
		if rows, ok := out["results"].([]catalog.ArtifactDownloadRow); ok {
			for _, r := range rows {
				switch {
				case r.Error != "":
					fmt.Printf("FAIL %s: %s\n", r.PackageID, r.Error)
				case r.Skipped:
					fmt.Printf("skip %s: %s\n", r.PackageID, r.Message)
				case r.CacheHit:
					fmt.Printf("cache %s → %s\n", r.PackageID, r.Path)
				default:
					fmt.Printf("ok %s → %s\n", r.PackageID, r.Path)
					if r.Message != "" {
						fmt.Printf("  %s\n", r.Message)
					}
				}
			}
		}
		if m, ok := out["manifest"].(string); ok && m != "" {
			fmt.Printf("manifest: %s\n", m)
		}
		return err
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if e := enc.Encode(out); e != nil {
		return e
	}
	return err
}

func cmdCatalogResolve(args []string) error {
	format := "json"
	windowsImage := ""
	var specs []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--format":
			if i+1 >= len(args) {
				return fmt.Errorf("--format requires json or text")
			}
			i++
			format = args[i]
		case a == "--format=json":
			format = "json"
		case a == "--format=text":
			format = "text"
		case a == "--image":
			if i+1 >= len(args) {
				return fmt.Errorf("--image requires an alias")
			}
			i++
			windowsImage = args[i]
		case a == "--local-catalog":
			// always local today
		case !strings.HasPrefix(a, "-"):
			specs = append(specs, a)
		default:
			return fmt.Errorf("unknown flag %s\nusage: fenpod catalog resolve [specs…] [--image ALIAS] [--format json|text]", a)
		}
	}
	if windowsImage == "" && len(specs) == 0 {
		return fmt.Errorf("usage: fenpod catalog resolve [specs…] [--image ALIAS] [--format json|text]")
	}
	cat, _, err := loadLocalCatalog()
	if err != nil {
		return err
	}
	platform := catalog.HostPlatformFromRaw(runtime.GOOS, runtime.GOARCH)
	out := map[string]any{"ok": true, "implementation": "go"}
	if windowsImage != "" {
		img, err := catalog.ResolveWindowsImageAlias(cat, windowsImage, runtime.GOARCH, runtime.GOOS)
		if err != nil {
			out["windows_image"] = map[string]any{"alias": windowsImage, "error": err.Error()}
		} else {
			out["windows_image"] = map[string]any{
				"alias":             img.Alias,
				"host_arch":         img.HostArch,
				"host_profile_key":  img.HostProfileKey,
				"image_manifest_id": img.ImageManifestID,
				"description":       img.Description,
				"download_hint":     "fenpod image download " + img.ImageManifestID,
			}
		}
	}
	if len(specs) > 0 {
		resolved, err := catalog.ResolveInstallSpecs(cat, specs, platform)
		if err != nil {
			out["packages_error"] = err.Error()
			out["ok"] = false
		} else {
			rows := make([]map[string]any, 0, len(resolved))
			for _, p := range resolved {
				rows = append(rows, map[string]any{
					"spec":       p.Spec.Raw,
					"package_id": p.PackageID,
					"provider":   p.Provider,
					"version":    p.Version,
					"target":     p.Target,
					"install":    p.Install,
				})
			}
			out["packages"] = rows
		}
	}
	if format == "text" {
		if wi, ok := out["windows_image"].(map[string]any); ok {
			if errMsg, has := wi["error"]; has {
				fmt.Printf("windows_image error: %v\n", errMsg)
			} else {
				fmt.Printf("windows_image: %v → %v\n", wi["alias"], wi["image_manifest_id"])
				fmt.Printf("  %v\n", wi["download_hint"])
			}
		}
		if errMsg, ok := out["packages_error"].(string); ok {
			fmt.Printf("packages error: %s\n", errMsg)
		}
		if pkgs, ok := out["packages"].([]map[string]any); ok {
			for _, p := range pkgs {
				fmt.Printf("package: %v (%v @ %v)\n", p["package_id"], p["provider"], p["version"])
			}
		}
		if out["ok"] == false {
			return fmt.Errorf("catalog resolve failed")
		}
		return nil
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(out); err != nil {
		return err
	}
	if out["ok"] == false {
		return fmt.Errorf("catalog resolve failed")
	}
	return nil
}

func cmdSearch(args []string) error {
	format := "text"
	scope := "all"
	section := "all"
	limit := 50
	query := ""
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--format":
			if i+1 >= len(args) {
				return fmt.Errorf("--format requires json or text")
			}
			i++
			format = args[i]
		case a == "--format=json":
			format = "json"
		case a == "--format=text":
			format = "text"
		case a == "--catalog-only":
			if scope == "images" {
				return fmt.Errorf("use only one of --catalog-only / --images-only")
			}
			scope = "catalog"
		case a == "--images-only":
			if scope == "catalog" {
				return fmt.Errorf("use only one of --catalog-only / --images-only")
			}
			scope = "images"
		case a == "--catalog-section" || a == "--section":
			if i+1 >= len(args) {
				return fmt.Errorf("%s requires a section", a)
			}
			i++
			section = args[i]
		case a == "--limit":
			if i+1 >= len(args) {
				return fmt.Errorf("--limit requires an integer")
			}
			i++
			n, err := strconv.Atoi(args[i])
			if err != nil {
				return fmt.Errorf("--limit: %w", err)
			}
			limit = n
		case a == "--local-catalog" || a == "--local-manifest":
			// local files are always used by Go path resolution today
		case !strings.HasPrefix(a, "-"):
			if query == "" {
				query = a
			} else {
				query += " " + a
			}
		default:
			return fmt.Errorf("unknown flag %s\nusage: fenpod search <query> [--format json|text] [--catalog-only|--images-only] [--limit N]", a)
		}
	}
	query = strings.TrimSpace(query)
	if query == "" {
		return fmt.Errorf("usage: fenpod search <query> [--format json|text] [--catalog-only|--images-only] [--limit N]")
	}
	root, err := paths.ResolveHarnessRoot("")
	if err != nil {
		return err
	}
	var catIndex, imgIndex map[string]any
	if scope == "all" || scope == "catalog" {
		cat, err := catalog.ReadFile(paths.CatalogLocalPath(root))
		if err != nil {
			return err
		}
		imx, err := catalog.LoadImageManifestIndex(paths.ImageManifestPath(root))
		if err != nil {
			return err
		}
		catIndex = catalog.BuildCatalogIndex(cat, imx)
	}
	if scope == "all" || scope == "images" {
		imgIndex, err = catalog.BuildImageManifestListing(paths.ImageManifestPath(root))
		if err != nil {
			return err
		}
	}
	var kinds []string
	if section != "all" {
		kinds = []string{section}
	}
	result := catalog.SearchCombined(catIndex, imgIndex, query, scope, limit, kinds)
	if format == "json" {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(result)
	}
	fmt.Print(catalog.FormatSearchResultsText(result, scope))
	return nil
}

func cmdCatalogValidate(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: fenpod catalog validate <catalog.json> [--format json]")
	}
	path := args[0]
	format := "text"
	for i := 1; i < len(args); i++ {
		switch args[i] {
		case "--format":
			if i+1 >= len(args) {
				return fmt.Errorf("--format requires json or text")
			}
			i++
			format = args[i]
		case "--format=json":
			format = "json"
		case "--format=text":
			format = "text"
		default:
			return fmt.Errorf("unknown flag %s", args[i])
		}
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var data any
	if err := json.Unmarshal(raw, &data); err != nil {
		return fmt.Errorf("parse catalog: %w", err)
	}
	if _, err := catalog.ValidatePayload(data); err != nil {
		return err
	}
	if format == "json" {
		enc := json.NewEncoder(os.Stdout)
		return enc.Encode(map[string]any{"ok": true, "path": path})
	}
	fmt.Println("ok")
	return nil
}

func cmdCatalogList(args []string) error {
	format := "json"
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--format":
			if i+1 >= len(args) {
				return fmt.Errorf("--format requires json or text")
			}
			i++
			format = args[i]
		case "--format=json":
			format = "json"
		case "--format=text":
			format = "text"
		default:
			return fmt.Errorf("unknown flag %s", args[i])
		}
	}
	root, err := paths.ResolveHarnessRoot("")
	if err != nil {
		return err
	}
	cat, err := catalog.ReadFile(paths.CatalogLocalPath(root))
	if err != nil {
		return err
	}
	idx := catalog.Index(cat)
	if format == "text" {
		fmt.Printf("packages=%d windows_images=%d bundles=%d host_tools=%d\n",
			len(idx["packages"].([]string)),
			len(idx["windows_images"].([]string)),
			len(idx["bundles"].([]string)),
			len(idx["host_tools"].([]string)))
		return nil
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(idx)
}

func cmdCatalogFetch(args []string) error {
	opts := catalog.FetchOptions{}
	format := "json"
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--offline" || a == "--local":
			opts.Offline = true
		case a == "--write-local":
			opts.WriteLocal = true
		case a == "--require-signature":
			opts.RequireSig = true
		case a == "--url":
			if i+1 >= len(args) {
				return fmt.Errorf("--url requires a value")
			}
			i++
			opts.URL = args[i]
		case a == "--format":
			if i+1 >= len(args) {
				return fmt.Errorf("--format requires json or text")
			}
			i++
			format = args[i]
		case a == "--format=json":
			format = "json"
		case a == "--format=text":
			format = "text"
		default:
			return fmt.Errorf("unknown flag %s\nusage: fenpod catalog fetch [--url URL] [--offline] [--write-local] [--require-signature]", a)
		}
	}
	res, err := catalog.Fetch(opts)
	if err != nil {
		return err
	}
	if format == "text" {
		fmt.Println(res.Message)
		if res.CachePath != "" {
			fmt.Printf("  cache: %s\n", res.CachePath)
		}
		if res.SignatureKey != "" {
			fmt.Printf("  signed: %s\n", res.SignatureKey)
		}
		return nil
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(res)
}

func parseStateArgs(args []string) (sub, file, format string, probe bool, err error) {
	if len(args) < 1 {
		return "", "", "", false, fmt.Errorf("usage: fenpod state init|show|add|remove|validate|plan|apply …")
	}
	sub = args[0]
	format = "text"
	if sub == "plan" {
		format = "json"
	}
	rest := args[1:]
	for i := 0; i < len(rest); i++ {
		a := rest[i]
		switch {
		case a == "--format":
			if i+1 >= len(rest) {
				return "", "", "", false, fmt.Errorf("--format requires json or text")
			}
			i++
			format = rest[i]
		case a == "--format=json":
			format = "json"
		case a == "--format=text":
			format = "text"
		case a == "--format=yaml":
			format = "yaml"
		case a == "--probe-runtime":
			probe = true
		case strings.HasPrefix(a, "-"):
			return "", "", "", false, fmt.Errorf("unknown flag %s", a)
		default:
			if file == "" {
				file = a
			}
		}
	}
	return sub, file, format, probe, nil
}

func loadWorkspaceProject(workspace string) (project.Project, error) {
	if workspace == "" {
		workspace = "."
	}
	proj, err := project.LoadForCLI(workspace)
	if err == nil {
		return proj, nil
	}
	// Allow bare workspace without fenpod.toml (state helpers only).
	abs, aerr := filepath.Abs(workspace)
	if aerr != nil {
		return project.Project{}, err
	}
	if st, serr := os.Stat(abs); serr == nil && st.IsDir() {
		return project.Project{WorkspaceRoot: abs}, nil
	}
	return project.Project{}, err
}

func cmdState(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: fenpod state init|show|add|remove|validate|plan|apply …")
	}
	switch args[0] {
	case "init":
		return cmdStateInit(args[1:])
	case "show":
		return cmdStateShow(args[1:])
	case "add":
		return cmdStateAdd(args[1:])
	case "remove":
		return cmdStateRemove(args[1:])
	case "apply":
		return cmdApply(args[1:])
	}

	sub, file, format, probe, err := parseStateArgs(args)
	if err != nil {
		return err
	}
	if file == "" || (sub != "validate" && sub != "plan") {
		return fmt.Errorf("usage: fenpod state validate|plan|apply <file> [--format json]")
	}
	if sub == "validate" {
		ok, msg := state.ValidateDocument(file)
		if format == "json" {
			enc := json.NewEncoder(os.Stdout)
			payload := map[string]any{"ok": ok, "message": msg, "path": file}
			if err := enc.Encode(payload); err != nil {
				return err
			}
			if !ok {
				return fmt.Errorf("%s", msg)
			}
			return nil
		}
		if !ok {
			return fmt.Errorf("%s", msg)
		}
		fmt.Println(msg)
		return nil
	}
	var extra []string
	if st, err := os.Stat(file); err == nil && !st.IsDir() {
		if proj, err := project.LoadForCLI(filepath.Dir(file)); err == nil {
			extra = proj.CatalogMergePaths
		}
	}
	ok, msg, plan := state.Plan(file, state.PlanOptions{
		ResolveCatalog: true,
		ExtraMerge:     extra,
		ProbeRuntime:   probe,
	})
	if !ok {
		return fmt.Errorf("%s", msg)
	}
	if format == "text" {
		fmt.Printf("plan-state OK source=%s phases=%v\n", plan["source"], plan["phases"])
		return nil
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(plan)
}

func cmdStateInit(args []string) error {
	template := "dev"
	force := false
	format := "json"
	workspace := "."
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--template":
			if i+1 >= len(args) {
				return fmt.Errorf("--template requires dev or catalog")
			}
			i++
			template = args[i]
		case a == "--force":
			force = true
		case a == "--format":
			if i+1 >= len(args) {
				return fmt.Errorf("--format requires json or text")
			}
			i++
			format = args[i]
		case a == "--format=json":
			format = "json"
		case a == "--format=text":
			format = "text"
		case !strings.HasPrefix(a, "-"):
			workspace = a
		default:
			return fmt.Errorf("unknown flag %s\nusage: fenpod state init [workspace] [--template dev|catalog] [--force]", a)
		}
	}
	proj, err := loadWorkspaceProject(workspace)
	if err != nil {
		return err
	}
	path, err := state.EnsureStateFile(proj, template, force)
	if err != nil {
		return err
	}
	if format == "text" {
		fmt.Println(path)
		return nil
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(map[string]any{
		"ok": true, "implementation": "go", "path": path, "template": template,
	})
}

func cmdStateShow(args []string) error {
	format := "yaml"
	workspace := "."
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--format":
			if i+1 >= len(args) {
				return fmt.Errorf("--format requires yaml or json")
			}
			i++
			format = args[i]
		case a == "--format=json":
			format = "json"
		case a == "--format=yaml" || a == "--format=text":
			format = "yaml"
		case !strings.HasPrefix(a, "-"):
			workspace = a
		default:
			return fmt.Errorf("unknown flag %s", a)
		}
	}
	proj, err := loadWorkspaceProject(workspace)
	if err != nil {
		return err
	}
	path, doc, err := state.LoadProjectState(proj, false, "dev")
	if err != nil {
		return err
	}
	if format == "json" {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(map[string]any{"ok": true, "implementation": "go", "path": path, "state": doc})
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	fmt.Print(string(raw))
	return nil
}

func cmdStateAdd(args []string) error {
	format := "json"
	workspace := "."
	var refs []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--format":
			if i+1 >= len(args) {
				return fmt.Errorf("--format requires json or text")
			}
			i++
			format = args[i]
		case a == "--format=json":
			format = "json"
		case a == "--format=text":
			format = "text"
		case a == "--workspace":
			if i+1 >= len(args) {
				return fmt.Errorf("--workspace requires a path")
			}
			i++
			workspace = args[i]
		case !strings.HasPrefix(a, "-"):
			refs = append(refs, a)
		default:
			return fmt.Errorf("unknown flag %s\nusage: fenpod state add <ref>… [--workspace DIR]", a)
		}
	}
	if len(refs) == 0 {
		return fmt.Errorf("usage: fenpod state add <ref>…  (e.g. win11pro, git:latest, bundle:windows-app-testing)")
	}
	proj, err := loadWorkspaceProject(workspace)
	if err != nil {
		return err
	}
	path, doc, err := state.LoadProjectState(proj, true, "dev")
	if err != nil {
		return err
	}
	root := proj.HarnessRoot
	if root == "" {
		root, err = paths.ResolveHarnessRoot(proj.WorkspaceRoot)
		if err != nil {
			// Workspace may be outside the harness (quickstart / smoke temp dirs).
			root, err = paths.ResolveHarnessRoot("")
			if err != nil {
				return err
			}
		}
	}
	cat, err := catalog.ReadFile(paths.CatalogLocalPath(root))
	if err != nil {
		return err
	}
	var messages []string
	for _, ref := range refs {
		var msg string
		doc, msg, err = state.AddCatalogRef(doc, cat, ref, runtime.GOARCH)
		if err != nil {
			return fmt.Errorf("%s: %w", ref, err)
		}
		messages = append(messages, msg)
	}
	if err := state.SaveDocument(path, doc); err != nil {
		return err
	}
	if format == "text" {
		for _, m := range messages {
			fmt.Println(m)
		}
		fmt.Println(path)
		return nil
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(map[string]any{
		"ok": true, "implementation": "go", "path": path, "messages": messages,
	})
}

func cmdStateRemove(args []string) error {
	format := "json"
	workspace := "."
	ref := ""
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--format":
			if i+1 >= len(args) {
				return fmt.Errorf("--format requires json or text")
			}
			i++
			format = args[i]
		case a == "--format=json":
			format = "json"
		case a == "--format=text":
			format = "text"
		case a == "--workspace":
			if i+1 >= len(args) {
				return fmt.Errorf("--workspace requires a path")
			}
			i++
			workspace = args[i]
		case !strings.HasPrefix(a, "-"):
			if ref == "" {
				ref = a
			} else {
				return fmt.Errorf("unexpected argument %s", a)
			}
		default:
			return fmt.Errorf("unknown flag %s\nusage: fenpod state remove <ref> [--workspace DIR]", a)
		}
	}
	if ref == "" {
		return fmt.Errorf("usage: fenpod state remove <ref>")
	}
	proj, err := loadWorkspaceProject(workspace)
	if err != nil {
		return err
	}
	path, doc, err := state.LoadProjectState(proj, false, "dev")
	if err != nil {
		return err
	}
	doc, msg, err := state.RemoveFromState(doc, ref)
	if err != nil {
		return err
	}
	if err := state.SaveDocument(path, doc); err != nil {
		return err
	}
	if format == "text" {
		fmt.Println(msg)
		return nil
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(map[string]any{
		"ok": true, "implementation": "go", "path": path, "message": msg,
	})
}

func cmdTrust(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: fenpod trust verify|key …")
	}
	switch args[0] {
	case "verify":
		return cmdTrustVerify(args[1:])
	case "key":
		return cmdTrustKey(args[1:])
	default:
		return fmt.Errorf("usage: fenpod trust verify|key …")
	}
}

func cmdTrustVerify(args []string) error {
	var catalogPath, sidecarPath string
	require := false
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--sidecar":
			if i+1 >= len(args) {
				return fmt.Errorf("--sidecar requires a path")
			}
			i++
			sidecarPath = args[i]
		case "--require-signature":
			require = true
		default:
			if strings.HasPrefix(args[i], "-") {
				return fmt.Errorf("unknown flag %s", args[i])
			}
			if catalogPath == "" {
				catalogPath = args[i]
			} else {
				return fmt.Errorf("unexpected argument %s", args[i])
			}
		}
	}
	if catalogPath == "" {
		return fmt.Errorf("usage: fenpod trust verify <catalog.json> [--sidecar file.sig] [--require-signature]")
	}
	raw, err := os.ReadFile(catalogPath)
	if err != nil {
		return err
	}
	// The signature file normally sits beside the catalog: use it without being told.
	if sidecarPath == "" {
		if st, err := os.Stat(catalogPath + ".sig"); err == nil && !st.IsDir() {
			sidecarPath = catalogPath + ".sig"
		}
	}
	var sidecar map[string]any
	if sidecarPath != "" {
		sb, err := os.ReadFile(sidecarPath)
		if err != nil {
			return err
		}
		if err := json.Unmarshal(sb, &sidecar); err != nil {
			return err
		}
	}
	store, err := trust.LoadTrustedKeys()
	if err != nil {
		return err
	}
	matched, err := trust.VerifyCatalogBytes(raw, sidecar, store, require)
	if err != nil {
		return err
	}
	out := map[string]any{"ok": true, "implementation": "go", "key_id": matched, "signed": matched != ""}
	if sidecarPath != "" {
		out["sidecar"] = sidecarPath
	}
	if matched != "" {
		out["message"] = "the signature by " + matched + " matches this file"
	} else {
		// Not an error unless asked for, but never to be mistaken for a pass.
		out["message"] = "no signature found: nothing was verified (--require-signature makes that an error)"
	}
	enc := json.NewEncoder(os.Stdout)
	return enc.Encode(out)
}

func cmdTrustKey(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: fenpod trust key list|add|remove …")
	}
	switch args[0] {
	case "list":
		return cmdTrustKeyList(args[1:])
	case "add":
		return cmdTrustKeyAdd(args[1:])
	case "remove":
		return cmdTrustKeyRemove(args[1:])
	default:
		return fmt.Errorf("usage: fenpod trust key list|add|remove …")
	}
}

func cmdTrustKeyList(args []string) error {
	format := "json"
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--format":
			if i+1 >= len(args) {
				return fmt.Errorf("--format requires json or text")
			}
			i++
			format = args[i]
		case a == "--format=json":
			format = "json"
		case a == "--format=text":
			format = "text"
		default:
			return fmt.Errorf("unknown flag %s", a)
		}
	}
	store, err := trust.LoadTrustedKeys()
	if err != nil {
		return err
	}
	ids := make([]string, 0, len(store.Keys))
	for id := range store.Keys {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	keys := make([]map[string]any, 0, len(ids))
	for _, id := range ids {
		k := store.Keys[id]
		keys = append(keys, map[string]any{
			"id": k.ID, "algorithm": k.Algorithm, "public_key": k.PublicKeyB64,
			"comment": k.Comment, "revoked": k.Revoked,
		})
	}
	if format == "text" {
		for _, k := range keys {
			rev := ""
			if k["revoked"] == true {
				rev = " [revoked]"
			}
			fmt.Printf("%s%s\t%s\n", k["id"], rev, k["comment"])
		}
		fmt.Printf("user_keyring: %s\n", trust.UserKeysPath())
		return nil
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(map[string]any{
		"ok": true, "implementation": "go",
		"user_path": trust.UserKeysPath(),
		"keys":      keys,
	})
}

func cmdTrustKeyAdd(args []string) error {
	format := "json"
	comment := ""
	revoked := false
	var positional []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--comment":
			if i+1 >= len(args) {
				return fmt.Errorf("--comment requires a value")
			}
			i++
			comment = args[i]
		case a == "--revoked":
			revoked = true
		case a == "--format":
			if i+1 >= len(args) {
				return fmt.Errorf("--format requires json or text")
			}
			i++
			format = args[i]
		case a == "--format=json":
			format = "json"
		case a == "--format=text":
			format = "text"
		case !strings.HasPrefix(a, "-"):
			positional = append(positional, a)
		default:
			return fmt.Errorf("unknown flag %s\nusage: fenpod trust key add <id> <public_key_b64> [--comment TEXT] [--revoked]", a)
		}
	}
	if len(positional) < 2 {
		return fmt.Errorf("usage: fenpod trust key add <id> <public_key_b64> [--comment TEXT] [--revoked]")
	}
	path := trust.UserKeysPath()
	if path == "" {
		return fmt.Errorf("cannot resolve user keyring path (set FENPOD_CONFIG_DIR or HOME)")
	}
	store, err := trust.LoadKeysFromFile(path)
	if err != nil {
		return err
	}
	key := trust.TrustedKey{
		ID: strings.TrimSpace(positional[0]), Algorithm: "ed25519",
		PublicKeyB64: strings.TrimSpace(positional[1]), Comment: comment, Revoked: revoked,
	}
	if err := key.Validate(); err != nil {
		return err
	}
	store.Keys[key.ID] = key
	if err := trust.SaveKeys(path, store); err != nil {
		return err
	}
	if format == "text" {
		fmt.Printf("trusted key %q saved → %s\n", key.ID, path)
		return nil
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(map[string]any{
		"ok": true, "implementation": "go", "path": path, "key_id": key.ID,
	})
}

func cmdTrustKeyRemove(args []string) error {
	format := "json"
	keyID := ""
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--format":
			if i+1 >= len(args) {
				return fmt.Errorf("--format requires json or text")
			}
			i++
			format = args[i]
		case a == "--format=json":
			format = "json"
		case a == "--format=text":
			format = "text"
		case !strings.HasPrefix(a, "-"):
			keyID = a
		default:
			return fmt.Errorf("unknown flag %s\nusage: fenpod trust key remove <id>", a)
		}
	}
	if keyID == "" {
		return fmt.Errorf("usage: fenpod trust key remove <id>")
	}
	path := trust.UserKeysPath()
	if path == "" {
		return fmt.Errorf("cannot resolve user keyring path")
	}
	store, err := trust.LoadKeysFromFile(path)
	if err != nil {
		return err
	}
	if _, ok := store.Keys[keyID]; !ok {
		return fmt.Errorf("key not in user keyring: %q", keyID)
	}
	delete(store.Keys, keyID)
	if err := trust.SaveKeys(path, store); err != nil {
		return err
	}
	if format == "text" {
		fmt.Printf("removed %q from %s\n", keyID, path)
		return nil
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(map[string]any{
		"ok": true, "implementation": "go", "path": path, "removed": keyID,
	})
}

func cmdProject(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: fenpod project validate|init|verify|up|state <workspace> …")
	}
	switch args[0] {
	case "up":
		return cmdProjectUp(args[1:])
	case "init":
		return cmdProjectInit(args[1:])
	case "verify":
		return cmdProjectVerify(args[1:])
	case "validate":
		return cmdProjectValidate(args[1:])
	case "state":
		return cmdProjectState(args[1:])
	default:
		return fmt.Errorf("usage: fenpod project validate|init|verify|up|state <workspace> …")
	}
}

func cmdProjectVerify(args []string) error {
	format := "text"
	workspace := "."
	var extra []string
	passthrough := false
	for i := 0; i < len(args); i++ {
		a := args[i]
		if passthrough {
			extra = append(extra, a)
			continue
		}
		switch {
		case a == "--":
			passthrough = true
		case a == "--format":
			if i+1 >= len(args) {
				return fmt.Errorf("--format requires json or text")
			}
			i++
			format = args[i]
		case a == "--format=json":
			format = "json"
		case a == "--format=text":
			format = "text"
		case strings.HasPrefix(a, "-"):
			return fmt.Errorf("unknown flag %s\nusage: fenpod project verify [workspace] [--format json|text] [-- extra args…]", a)
		default:
			workspace = a
		}
	}
	proj, err := project.LoadForCLI(workspace)
	if err != nil {
		return err
	}
	res, err := project.RunVerify(proj, extra)
	if format == "json" {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(res)
		if err != nil {
			return err
		}
		return nil
	}
	if err != nil {
		return err
	}
	fmt.Printf("project verify OK: %s\n", res.Message)
	return nil
}

func cmdProjectInit(args []string) error {
	format := "json"
	force := false
	template := project.InitTemplateDevMinimal
	workspace := "."
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--force":
			force = true
		case a == "--template":
			if i+1 >= len(args) {
				return fmt.Errorf("--template requires a value")
			}
			i++
			template = args[i]
		case a == "--format":
			if i+1 >= len(args) {
				return fmt.Errorf("--format requires json or text")
			}
			i++
			format = args[i]
		case a == "--format=json":
			format = "json"
		case a == "--format=text":
			format = "text"
		case !strings.HasPrefix(a, "-"):
			workspace = a
		default:
			return fmt.Errorf("unknown flag %s\nusage: fenpod project init [workspace] [--template dev-minimal] [--force]", a)
		}
	}
	res, err := project.Init(project.InitOptions{Workspace: workspace, Template: template, Force: force})
	if err != nil {
		return err
	}
	if format == "text" {
		fmt.Println(res.TOMLPath)
		for _, s := range res.NextSteps {
			fmt.Printf("  next: %s\n", s)
		}
		return nil
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(res)
}

func cmdProjectValidate(args []string) error {
	target := "."
	format := "text"
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--format":
			if i+1 >= len(args) {
				return fmt.Errorf("--format requires json or text")
			}
			i++
			format = args[i]
		case a == "--format=json":
			format = "json"
		case a == "--format=text":
			format = "text"
		case strings.HasPrefix(a, "-"):
			return fmt.Errorf("unknown flag %s", a)
		default:
			target = a
		}
	}
	proj, err := project.LoadForCLI(target)
	if err != nil {
		return err
	}
	nat := project.ResolveNATRules(proj)
	effectiveVM := project.EffectiveVMName(&proj)
	if format == "json" {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(map[string]any{
			"ok":               true,
			"toml_path":        proj.TOMLPath,
			"workspace_root":   proj.WorkspaceRoot,
			"harness_root":     proj.HarnessRoot,
			"dual_root":        proj.DualRoot(),
			"workspace_id":     proj.WorkspaceID,
			"vm_name":          effectiveVM,
			"vm_name_config":   proj.VMName,
			"state_file":       proj.StateFile,
			"nat_rules":        len(nat),
			"nat_declared":     len(proj.NATForwards),
			"include_standard": proj.NetworkIncludeStandardNAT,
		})
	}
	fmt.Printf("fenpod.toml: %s\n", proj.TOMLPath)
	fmt.Printf("workspace_root: %s\n", proj.WorkspaceRoot)
	fmt.Printf("harness_root: %s\n", proj.HarnessRoot)
	fmt.Printf("dual_root: %v\n", proj.DualRoot())
	fmt.Printf("shares: harness=%q workspace=%q\n", proj.ShareHarness, proj.ShareWorkspace)
	if proj.WorkspaceID != "" {
		fmt.Printf("workspace.id: %s\n", proj.WorkspaceID)
	}
	if proj.VMName != "" {
		fmt.Printf("vm.name: %s\n", proj.VMName)
	}
	fmt.Printf("vm_name (effective): %s\n", effectiveVM)
	fmt.Printf("network.include_standard: %v\n", proj.NetworkIncludeStandardNAT)
	fmt.Printf("network.forward (declared): %d\n", len(proj.NATForwards))
	fmt.Printf("network.forward (effective): %d\n", len(nat))
	if proj.StateFile != "" {
		present := "missing"
		if st, err := os.Stat(proj.StateFile); err == nil && !st.IsDir() {
			present = "present"
		}
		fmt.Printf("state.file: %s (%s)\n", proj.StateFile, present)
	}
	return nil
}

func cmdPaths(args []string) error {
	format := "json"
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--format":
			if i+1 >= len(args) {
				return fmt.Errorf("--format requires json or text")
			}
			i++
			format = args[i]
		case "--format=json":
			format = "json"
		case "--format=text":
			format = "text"
		default:
			return fmt.Errorf("unknown flag %s", args[i])
		}
	}
	payload := map[string]any{
		"windows_vm_relpath":                 filepath.ToSlash(paths.WindowsVMRelpath()),
		"artifact_http_base":                 env.ArtifactHTTPBaseURLLabel(),
		"agent_use_tasks":                    env.AgentUseTasks(),
		"agent_tasks_fallback":               env.AgentTasksFallbackEnabled(),
		"default_vm_hostname":                env.DefaultVMHostname(),
		"guest_url_catalog_item_timeout_sec": env.GuestURLCatalogItemTimeoutSec(),
	}
	if root, err := paths.ResolveHarnessRoot(""); err == nil {
		payload["harness_root"] = root
	}
	switch format {
	case "json":
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(payload)
	case "text":
		fmt.Printf("windows_vm_relpath=%s\n", payload["windows_vm_relpath"])
		return nil
	default:
		return fmt.Errorf("unknown --format %s (want json or text)", format)
	}
}

func cmdVersion(args []string) error {
	format := "text"
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--format":
			if i+1 >= len(args) {
				return fmt.Errorf("--format requires json or text")
			}
			i++
			format = args[i]
		case "--format=json":
			format = "json"
		case "--format=text":
			format = "text"
		default:
			return fmt.Errorf("unknown flag %s", args[i])
		}
	}
	ed := string(edition.Get())
	lic := license.Evaluate()
	switch format {
	case "json":
		enc := json.NewEncoder(os.Stdout)
		return enc.Encode(map[string]any{
			"implementation": "go",
			"name":           "fenpod",
			"version":        version,
			"edition":        ed,
			"pro_binary":     edition.ProBinary(),
			"license": map[string]any{
				"status":  string(lic.Status),
				"enabled": lic.Enabled,
				"path":    lic.Path,
				"message": lic.Message,
			},
		})
	case "text":
		fmt.Printf("fenpod %s (%s, go)\n", version, ed)
		if edition.ProBinary() && !edition.IsPro() {
			fmt.Printf("pro binary: yes (Community fallback — %s)\n", lic.Status)
		}
		if lic.Status != license.StatusMissing || edition.ProBinary() {
			fmt.Printf("license: %s\n", lic.Message)
		}
		return nil
	default:
		return fmt.Errorf("unknown --format %s (want json or text)", format)
	}
}

// wantsGenericHelp reports whether "fenpod <verb> --help" should print the
// built-in help: not when an extension handles the verb (it prints its own).
func wantsGenericHelp(args []string) bool {
	if len(args) < 1 {
		return false
	}
	// --help right after the command, or after its subcommand
	// ("fenpod project up --help").
	if !firstArgIsHelp(args[1:]) && !(len(args) > 2 && !strings.HasPrefix(args[1], "-") && firstArgIsHelp(args[2:])) {
		return false
	}
	_, ext := ext.LookupHostCLI(args[0])
	return !ext
}

func firstArgIsHelp(args []string) bool {
	return len(args) >= 1 && (args[0] == "--help" || args[0] == "-h")
}

// ProInfoURL is where Pro gate messages point (set with
// -ldflags "-X main.ProInfoURL=…").
var ProInfoURL = "https://fenpod.com/pricing"

func proRequiredMsg(feature string) string {
	lic := license.Evaluate()
	hint := ext.ProHint(string(lic.Status))
	if hint == "" {
		switch {
		case lic.Status == license.StatusInvalid:
			return fmt.Sprintf("%s is a Fenpod Pro feature — licence at %s is invalid: %s — %s", feature, lic.Path, lic.Message, ProInfoURL)
		case lic.Enabled && !edition.ProBinary():
			return feature + " is a Fenpod Pro feature — this is the Community build; install the Pro build to use your licence — " + ProInfoURL
		}
		hint = ProInfoURL
	}
	if lic.Status == license.StatusExpired {
		return feature + " requires an active Fenpod Pro license (expired; Community features keep working) — " + hint
	}
	return feature + " is a Fenpod Pro feature — " + hint
}

func cmdLicense(args []string) error {
	usage := "usage: fenpod license status|activate <file>"
	for _, sub := range ext.LicenseCLISubs() {
		if sub == "activate" {
			usage = strings.Replace(usage, "<file>", "<key|file>", 1)
		} else if sub != "status" {
			usage += "|" + sub
		}
	}
	if len(args) == 0 {
		return errors.New(usage)
	}
	if h, ok := ext.LookupLicenseCLI(args[0]); ok {
		if err := h(args[1:]); !errors.Is(err, ext.ErrNotHandled) {
			return err
		}
	}
	switch args[0] {
	case "status":
		lic := license.Evaluate()
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(map[string]any{
			"edition":    string(edition.Get()),
			"pro_binary": edition.ProBinary(),
			"license":    lic,
		})
	case "activate":
		if len(args) < 2 {
			return errors.New("usage: fenpod license activate <file>")
		}
		dest, err := license.Activate(args[1])
		if err != nil {
			return err
		}
		fmt.Printf("license activated: %s\n", dest)
		fmt.Println(license.Evaluate().Message)
		if !edition.ProBinary() {
			fmt.Println("note: this is a Community binary — install the Pro-capable fenpod, then run any fenpod command to enable Pro")
		} else {
			fmt.Println("next: start a new fenpod process so Pro features load (license is checked at startup)")
		}
		return nil
	case "trial", "buy":
		return fmt.Errorf("fenpod license %s is not available in Fenpod Community — see %s", args[0], ProInfoURL)
	default:
		return errors.New(usage)
	}
}

func cmdBuildProvisioningISO(args []string) error {
	vmDir := ""
	output := ""
	tokenVMDir := ""
	format := "text"
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "--vm-dir":
			if i+1 >= len(args) {
				return fmt.Errorf("--vm-dir requires a path")
			}
			i++
			vmDir = args[i]
		case strings.HasPrefix(args[i], "--vm-dir="):
			vmDir = strings.TrimPrefix(args[i], "--vm-dir=")
		case args[i] == "--output" || args[i] == "-o":
			if i+1 >= len(args) {
				return fmt.Errorf("--output requires a path")
			}
			i++
			output = args[i]
		case strings.HasPrefix(args[i], "--output="):
			output = strings.TrimPrefix(args[i], "--output=")
		case args[i] == "--token-vm-dir":
			if i+1 >= len(args) {
				return fmt.Errorf("--token-vm-dir requires a path")
			}
			i++
			tokenVMDir = args[i]
		case strings.HasPrefix(args[i], "--token-vm-dir="):
			tokenVMDir = strings.TrimPrefix(args[i], "--token-vm-dir=")
		case args[i] == "--format":
			if i+1 >= len(args) {
				return fmt.Errorf("--format requires json or text")
			}
			i++
			format = args[i]
		case args[i] == "--format=json":
			format = "json"
		case args[i] == "--format=text":
			format = "text"
		default:
			return fmt.Errorf("unknown flag %s", args[i])
		}
	}
	harness, err := paths.ResolveHarnessRoot("")
	if err != nil {
		return err
	}
	if vmDir == "" {
		vmDir = filepath.Join(harness, paths.WindowsVMRelpath())
	}
	out, err := provision.BuildProvisioningISO(provision.BuildISOOptions{
		VMDir:       vmDir,
		HarnessRoot: harness,
		TokenVMDir:  tokenVMDir,
		OutputISO:   output,
		Catalog:     provision.EmptyCatalogSplit(),
	})
	if err != nil {
		return err
	}
	if format == "json" {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(map[string]any{"ok": true, "iso": out, "vm_dir": vmDir})
	}
	fmt.Printf("Provisioning ISO: %s\n", out)
	return nil
}

type applyHostArgs struct {
	dryRun, skipISO bool
	format          string
	statePath       string
	projectDir      string
}

func cmdApplyHost(a applyHostArgs) error {
	if a.projectDir == "" {
		a.projectDir = "."
	}
	proj, err := loadWorkspaceProject(a.projectDir)
	if err != nil {
		return err
	}
	stateFile := a.statePath
	if stateFile == "" {
		stateFile = state.ResolveStatePath(proj)
	}
	doc, err := state.LoadDocument(stateFile)
	if err != nil {
		return fmt.Errorf("load state %s: %w", stateFile, err)
	}
	cat, root, err := loadLocalCatalog()
	if err != nil {
		return err
	}
	if proj.HarnessRoot != "" {
		root = proj.HarnessRoot
	}
	res := apply.HostConverge(apply.HostConvergeOptions{
		Doc: doc, Catalog: cat, Repo: root, DryRun: a.dryRun, SkipISO: a.skipISO,
	})
	if a.format == "json" {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		payload := map[string]any{
			"ok": res.OK, "status": res.Status, "message": res.Message,
			"implementation": res.Implementation, "state": stateFile,
			"host_steps": res.HostSteps, "pending_guest": res.PendingGuest, "errors": res.Errors,
		}
		if err := enc.Encode(payload); err != nil {
			return err
		}
		if !res.OK {
			return fmt.Errorf("%s", res.Message)
		}
		return nil
	}
	fmt.Printf("%s (%s)\n", res.Message, res.Status)
	for _, s := range res.HostSteps {
		fmt.Printf("  host: %v\n", s)
	}
	for _, s := range res.PendingGuest {
		fmt.Printf("  guest-pending: %v\n", s)
	}
	for _, e := range res.Errors {
		fmt.Fprintf(os.Stderr, "  • %s\n", e)
	}
	if !res.OK {
		return fmt.Errorf("%s", res.Status)
	}
	return nil
}

func cmdApply(args []string) error {
	guestOnly := false
	dryRun := false
	resume := false
	fromScratch := false
	skipGate := false
	skipISO := false
	format := "text"
	planPath := ""
	statePath := ""
	projectDir := ""
	vmDir := ""
	vmName := ""
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--guest":
			guestOnly = true
		case a == "--dry-run":
			dryRun = true
		case a == "--resume":
			resume = true
		case a == "--from-scratch":
			fromScratch = true
		case a == "--skip-health-gate":
			skipGate = true
		case a == "--skip-iso-download":
			skipISO = true
		case a == "--format":
			if i+1 >= len(args) {
				return fmt.Errorf("--format requires json or text")
			}
			i++
			format = args[i]
		case a == "--format=json":
			format = "json"
		case a == "--format=text":
			format = "text"
		case a == "--plan":
			if i+1 >= len(args) {
				return fmt.Errorf("--plan requires a path")
			}
			i++
			planPath = args[i]
		case strings.HasPrefix(a, "--plan="):
			planPath = strings.TrimPrefix(a, "--plan=")
		case a == "--state" || a == "--from-state":
			if i+1 >= len(args) {
				return fmt.Errorf("%s requires a path", a)
			}
			i++
			statePath = args[i]
		case a == "--project" || a == "-C":
			if i+1 >= len(args) {
				return fmt.Errorf("--project requires a path")
			}
			i++
			projectDir = args[i]
		case a == "--vm-dir":
			if i+1 >= len(args) {
				return fmt.Errorf("--vm-dir requires a path")
			}
			i++
			vmDir = args[i]
		case a == "--vm-name":
			if i+1 >= len(args) {
				return fmt.Errorf("--vm-name requires a name")
			}
			i++
			vmName = args[i]
		default:
			return fmt.Errorf("unknown flag %s (usage: fenpod apply [--project DIR|--state FILE] [--plan FILE] [--guest] [--dry-run] [--format json|text]; see fenpod apply --help)", a)
		}
	}
	if !guestOnly {
		return cmdApplyHost(applyHostArgs{
			dryRun: dryRun, skipISO: skipISO, format: format,
			statePath: statePath, projectDir: projectDir,
		})
	}
	var proj *project.Project
	if projectDir == "" {
		projectDir = "."
	}
	if loaded, err := project.LoadForCLI(projectDir); err == nil {
		proj = &loaded
	} else if planPath == "" {
		return fmt.Errorf("load project: %w (or pass --plan)", err)
	}
	vmName = project.ResolveVMName(vmName, projectDir)
	if vmDir == "" && vmName != "" {
		d, err := paths.QemuVMDir(vmName)
		if err != nil {
			return err
		}
		vmDir = d
	}
	scriptPkgs, scriptErr := resolveGuestScriptPackages(proj, statePath)
	if scriptErr != nil {
		return scriptErr
	}
	effectivePlan := planPath
	if effectivePlan == "" && proj != nil {
		synced, _, syncErr := guest.SyncGuestCatalogPlan(guest.SyncPlanOptions{
			Project:      proj,
			StatePath:    statePath,
			PreferRemote: true,
		})
		if syncErr != nil {
			return fmt.Errorf("sync guest catalog plan: %w", syncErr)
		}
		effectivePlan = synced
	}
	// Hold artifact HTTP across catalog-plan + guest_script (Python keep-alive parity).
	var releaseArt func()
	if proj != nil && env.ArtifactHTTPEnabled() && !dryRun {
		rel, _, artErr := artifact.Acquire(artifact.Roots{
			HarnessRoot:   proj.HarnessRoot,
			WorkspaceRoot: proj.WorkspaceRoot,
			ProgressDir:   filepath.Join(proj.WorkspaceRoot, ".fenpod", "progress"),
		})
		if artErr != nil {
			return fmt.Errorf("artifact HTTP: %w", artErr)
		}
		releaseArt = rel
		defer releaseArt()
	}
	var res apply.ApplyResult
	if effectivePlan == "" && len(scriptPkgs) > 0 {
		res = apply.ApplyResult{OK: true, Status: "noop", Message: "no catalog-plan steps"}
	} else {
		res = apply.ApplyGuestCatalogPlan(apply.ApplyOptions{
			Project:  proj,
			PlanPath: effectivePlan,
			VMDir:    vmDir,
			DryRun:   dryRun,
			Resume:   resume,
			SkipGate: skipGate,
		})
	}
	if fromScratch && proj != nil {
		scratch.ClearFromScratchApplyState(proj)
	}
	if res.OK && len(scriptPkgs) > 0 {
		scriptRes := apply.GuestScriptInstalls(apply.GuestScriptInstallOptions{
			Project: proj, Packages: scriptPkgs, VMDir: vmDir, DryRun: dryRun, RunID: res.RunID, Resume: resume, FromScratch: fromScratch,
		})
		if !scriptRes.OK {
			res = scriptRes
		} else {
			res.GuestSteps = append(res.GuestSteps, scriptRes.GuestSteps...)
			if scriptRes.Status != "noop" {
				res.Message = strings.TrimSpace(res.Message + "; " + scriptRes.Message)
				if dryRun {
					res.Status = "dry_run"
				}
			}
		}
	}
	if format == "json" {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(res); err != nil {
			return err
		}
		if !res.OK {
			return fmt.Errorf("%s", res.Message)
		}
		return nil
	}
	fmt.Printf("%s\n", res.Message)
	for _, e := range res.Errors {
		fmt.Fprintf(os.Stderr, "  • %s\n", e)
	}
	if !res.OK {
		return fmt.Errorf("%s", res.Status)
	}
	return nil
}

func resolveGuestScriptPackages(proj *project.Project, statePath string) ([]catalog.ResolvedPackage, error) {
	pkgs, err := guest.ResolveStatePackages(proj, statePath)
	if err != nil {
		return nil, err
	}
	pkgs = guest.FilterGuestScriptPackages(pkgs)
	return guest.FilterGuestScriptPackagesByID(pkgs, env.GuestScriptOnlyPackageIDs()), nil
}

func cmdCreateVM(args []string) error {
	format := "json"
	dryRun := false
	retryIncomplete := false
	unattendPath := ""
	virtioISO := ""
	driverTree := ""
	repackCache := ""
	imageIndexSet := false
	noSystemProvisioning := false
	withPostInstall := false
	postInstallCommand := ""
	postInstallGuestPath := ""
	projectDir := ""
	vmNameExplicit := false
	spec := qemu.CreateVmSpec{
		VMUser:     env.DefaultVMUser(),
		VMPassword: env.DefaultVMPassword(),
		VMHostname: env.DefaultVMHostname(),
		ImageIndex: unattend.DefaultImageIndex,
		DiskGB:     64,
	}
	// Processors and memory: --cpus / --memory-mb when given, else the project's
	// resource profile reduced to this host (as project up does).
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--dry-run":
			dryRun = true
		case a == "--retry-incomplete" || a == "--retry-unattended":
			retryIncomplete = true
		case a == "--install-iso-repacked":
			spec.InstallISORepacked = true
		case a == "--attended-install" || a == "--attended":
			spec.AttendedInstall = true
		case a == "--no-system-provisioning":
			noSystemProvisioning = true
		case a == "--with-post-install":
			withPostInstall = true
		case a == "--post-install-command":
			if i+1 >= len(args) {
				return fmt.Errorf("--post-install-command requires a value")
			}
			i++
			postInstallCommand = args[i]
			withPostInstall = true
		case a == "--post-install-guest-path":
			if i+1 >= len(args) {
				return fmt.Errorf("--post-install-guest-path requires a path")
			}
			i++
			postInstallGuestPath = args[i]
			withPostInstall = true
		case a == "--format":
			if i+1 >= len(args) {
				return fmt.Errorf("--format requires json or text")
			}
			i++
			format = args[i]
		case a == "--format=json":
			format = "json"
		case a == "--format=text":
			format = "text"
		case a == "--vm-name":
			if i+1 >= len(args) {
				return fmt.Errorf("--vm-name requires a name")
			}
			i++
			spec.VMName = args[i]
			vmNameExplicit = true
		case strings.HasPrefix(a, "--vm-name="):
			spec.VMName = strings.TrimPrefix(a, "--vm-name=")
			vmNameExplicit = true
		case a == "--project" || a == "-C":
			if i+1 >= len(args) {
				return fmt.Errorf("--project requires a path")
			}
			i++
			projectDir = args[i]
		case a == "--windows-iso":
			if i+1 >= len(args) {
				return fmt.Errorf("--windows-iso requires a path")
			}
			i++
			spec.WindowsISO = args[i]
		case strings.HasPrefix(a, "--windows-iso="):
			spec.WindowsISO = strings.TrimPrefix(a, "--windows-iso=")
		case a == "--unattend":
			if i+1 >= len(args) {
				return fmt.Errorf("--unattend requires a path")
			}
			i++
			unattendPath = args[i]
		case a == "--virtio-iso":
			if i+1 >= len(args) {
				return fmt.Errorf("--virtio-iso requires a path")
			}
			i++
			virtioISO = args[i]
		case a == "--driver-tree":
			if i+1 >= len(args) {
				return fmt.Errorf("--driver-tree requires a path")
			}
			i++
			driverTree = args[i]
		case a == "--repack-cache":
			if i+1 >= len(args) {
				return fmt.Errorf("--repack-cache requires a path")
			}
			i++
			repackCache = args[i]
		case a == "--disk-gb":
			if i+1 >= len(args) {
				return fmt.Errorf("--disk-gb requires an integer")
			}
			i++
			n, err := strconv.Atoi(args[i])
			if err != nil {
				return fmt.Errorf("--disk-gb: %w", err)
			}
			spec.DiskGB = n
		case a == "--memory-mb":
			if i+1 >= len(args) {
				return fmt.Errorf("--memory-mb requires an integer")
			}
			i++
			n, err := strconv.Atoi(args[i])
			if err != nil {
				return fmt.Errorf("--memory-mb: %w", err)
			}
			spec.MemoryMB = n
		case a == "--cpus":
			if i+1 >= len(args) {
				return fmt.Errorf("--cpus requires an integer")
			}
			i++
			n, err := strconv.Atoi(args[i])
			if err != nil {
				return fmt.Errorf("--cpus: %w", err)
			}
			spec.CPUs = n
		case a == "--provisioning-iso":
			if i+1 >= len(args) {
				return fmt.Errorf("--provisioning-iso requires a path")
			}
			i++
			spec.ProvisioningISO = args[i]
		case a == "--image-index":
			if i+1 >= len(args) {
				return fmt.Errorf("--image-index requires an integer")
			}
			i++
			n, err := strconv.Atoi(args[i])
			if err != nil {
				return fmt.Errorf("--image-index: %w", err)
			}
			spec.ImageIndex = n
			imageIndexSet = true
		case a == "--vm-user":
			if i+1 >= len(args) {
				return fmt.Errorf("--vm-user requires a value")
			}
			i++
			spec.VMUser = args[i]
		case a == "--vm-password":
			if i+1 >= len(args) {
				return fmt.Errorf("--vm-password requires a value")
			}
			i++
			spec.VMPassword = args[i]
		case a == "--vm-hostname":
			if i+1 >= len(args) {
				return fmt.Errorf("--vm-hostname requires a value")
			}
			i++
			spec.VMHostname = args[i]
		default:
			return fmt.Errorf(
				"unknown flag %s\nusage: fenpod create-vm --windows-iso <iso> [--unattend XML|--install-iso-repacked] [--vm-name NAME]",
				a,
			)
		}
	}
	if !vmNameExplicit {
		spec.VMName = project.ResolveVMName("", projectDir)
	}
	var sizeProject *project.Project
	if projectDir != "" {
		if loaded, err := project.LoadForCLI(projectDir); err == nil {
			spec.NATRules = project.ResolveNATRules(loaded)
			sizeProject = &loaded
		}
	}
	if spec.CPUs == 0 || spec.MemoryMB == 0 {
		size, why, err := projectup.ResolveVMSize(sizeProject)
		if err != nil {
			return err
		}
		if spec.CPUs == 0 {
			spec.CPUs = size.CPUs
		}
		if spec.MemoryMB == 0 {
			spec.MemoryMB = size.MemoryMB
		}
		if !dryRun {
			fmt.Fprintf(os.Stderr, "VM size: %d processors, %d MB memory (%s)\n", spec.CPUs, spec.MemoryMB, why)
		}
	}
	if root, err := paths.ResolveHarnessRoot(""); err == nil {
		spec.RepoRoot = root
	}
	if spec.WindowsISO != "" && repack.IsRepackedInstallISOPath(spec.WindowsISO) {
		spec.InstallISORepacked = true
	}
	needsRepack := installiso.NeedsRepack(spec)
	if noSystemProvisioning {
		spec.ProvisioningISO = ""
		spec.AttachProvisioningAfterStart = false
	}
	if dryRun {
		payload := map[string]any{
			"ok": true, "dry_run": true, "implementation": "go",
			"vm_name": spec.VMName, "windows_iso": spec.WindowsISO,
			"install_iso_repacked": spec.InstallISORepacked, "disk_gb": spec.DiskGB,
			"will_repack": needsRepack, "unattend": unattendPath, "will_render_unattend": needsRepack,
			"image_index": spec.ImageIndex, "image_index_explicit": imageIndexSet,
			"system_provisioning": !noSystemProvisioning,
			"with_post_install":   withPostInstall,
			"attended_install":    spec.AttendedInstall,
			"vm_hostname":         spec.VMHostname,
		}
		if withPostInstall {
			payload["post_install_command"] = postInstallCommand
			payload["post_install_guest_path"] = postInstallGuestPath
			payload["post_install_note"] = "Go host uses fenpod-agent SetupComplete path; legacy guestcontrol post-install is not run"
		}
		if format == "text" {
			fmt.Printf("would create-vm name=%s iso=%s repacked=%v will_repack=%v disk_gb=%d system_provisioning=%v\n",
				spec.VMName, spec.WindowsISO, spec.InstallISORepacked, needsRepack, spec.DiskGB, !noSystemProvisioning)
			return nil
		}
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(payload)
	}
	if withPostInstall && (postInstallCommand != "" || postInstallGuestPath != "") {
		fmt.Fprintln(os.Stderr, "warning: --with-post-install / post-install-* accepted but Go create-vm uses agent SetupComplete (legacy guestcontrol post-install not run)")
	}
	if err := installiso.PrepareForCreate(installiso.PrepareOptions{
		Spec:             &spec,
		UnattendTemplate: unattendPath,
		RepackCache:      repackCache,
		VirtioISO:        virtioISO,
		DriverTree:       driverTree,
		ImageIndexSet:    imageIndexSet,
		OnIndexResolved: func(index int, source string) {
			fmt.Fprintf(os.Stderr, "fenpod: unattended image index %d (%s)\n", index, source)
		},
	}); err != nil {
		return err
	}
	created, err := qemu.CreateAndLaunchVM(spec, retryIncomplete)
	if err != nil {
		return err
	}
	payload := map[string]any{
		"ok": true, "implementation": "go", "vm_name": spec.VMName,
		"vm_dir": created.VMDir, "disk": created.Disk, "pid_file": created.PidFile,
		"started": created.Started, "message": created.Message,
		"windows_iso": spec.WindowsISO, "install_iso_repacked": spec.InstallISORepacked,
	}
	if format == "text" {
		fmt.Println(created.Message)
		return nil
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(payload)
}

func cmdHelp(args []string) error {
	if len(args) > 0 && !isHelpFlag(args[0]) {
		d, ok := lookupCommandDoc(args[0])
		if !ok {
			return fmt.Errorf("unknown command %q (try: fenpod help)", args[0])
		}
		printCommandHelp(os.Stdout, d)
		return nil
	}
	printGroupedHelp(os.Stdout)
	fmt.Println("\nMicrosoft ISO resolve: when Microsoft's bot protection blocks the direct download: fenpod image download <id> --manual (paste the link from your own browser), or register an ISO you downloaded with fenpod image local use.")
	if imagedl.HasBrowserSupport() {
		fmt.Println("This build also has the browser fallback: check with fenpod image install-browser; --interactive opens a visible window you click through.")
	}
	return nil
}

func cmdUnattend(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: fenpod unattend render [-o PATH] [--template PATH] [--vm-user U] [--vm-password P]")
	}
	switch args[0] {
	case "render":
		return cmdUnattendRender(args[1:])
	default:
		return fmt.Errorf("usage: fenpod unattend render [-o PATH]")
	}
}

func cmdUnattendRender(args []string) error {
	format := "json"
	outPath := ""
	templatePath := ""
	params := unattend.DefaultRenderParams()
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--format":
			if i+1 >= len(args) {
				return fmt.Errorf("--format requires json or text")
			}
			i++
			format = args[i]
		case a == "--format=json":
			format = "json"
		case a == "--format=text":
			format = "text"
		case a == "-o" || a == "--output":
			if i+1 >= len(args) {
				return fmt.Errorf("%s requires a path", a)
			}
			i++
			outPath = args[i]
		case a == "--template":
			if i+1 >= len(args) {
				return fmt.Errorf("--template requires a path")
			}
			i++
			templatePath = args[i]
		case a == "--vm-user":
			if i+1 >= len(args) {
				return fmt.Errorf("--vm-user requires a value")
			}
			i++
			params.VMUser = args[i]
		case a == "--vm-password":
			if i+1 >= len(args) {
				return fmt.Errorf("--vm-password requires a value")
			}
			i++
			params.VMPassword = args[i]
		case a == "--vm-hostname":
			if i+1 >= len(args) {
				return fmt.Errorf("--vm-hostname requires a value")
			}
			i++
			params.VMHostname = args[i]
		case a == "--image-index":
			if i+1 >= len(args) {
				return fmt.Errorf("--image-index requires an integer")
			}
			i++
			n, err := strconv.Atoi(args[i])
			if err != nil {
				return fmt.Errorf("--image-index: %w", err)
			}
			params.ImageIndex = n
		case a == "--os-arch":
			if i+1 >= len(args) {
				return fmt.Errorf("--os-arch requires arm64 or amd64")
			}
			i++
			params.OSArch = args[i]
		default:
			return fmt.Errorf("unknown flag %s", a)
		}
	}
	if outPath == "" {
		cache, err := repack.DefaultCacheDir()
		if err != nil {
			cache = os.TempDir()
		}
		outPath = filepath.Join(cache, "Autounattend-rendered.xml")
	}
	path, err := unattend.PrepareForQEMUInstall(unattend.PrepareOptions{
		TemplatePath: templatePath,
		OutputPath:   outPath,
		Params:       params,
	})
	if err != nil {
		return err
	}
	if format == "text" {
		fmt.Println(path)
		return nil
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(map[string]any{
		"ok": true, "implementation": "go", "path": path,
		"os_arch": params.OSArch, "image_index": params.ImageIndex,
	})
}

func cmdStartVM(args []string) error {
	format := "json"
	vmName := ""
	projectDir := ""
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--format":
			if i+1 >= len(args) {
				return fmt.Errorf("--format requires json or text")
			}
			i++
			format = args[i]
		case a == "--format=json":
			format = "json"
		case a == "--format=text":
			format = "text"
		case a == "--vm-name":
			if i+1 >= len(args) {
				return fmt.Errorf("--vm-name requires a name")
			}
			i++
			vmName = args[i]
		case strings.HasPrefix(a, "--vm-name="):
			vmName = strings.TrimPrefix(a, "--vm-name=")
		case a == "--project" || a == "-C":
			if i+1 >= len(args) {
				return fmt.Errorf("--project requires a path")
			}
			i++
			projectDir = args[i]
		default:
			return fmt.Errorf("unknown flag %s", a)
		}
	}
	vmName = project.ResolveVMName(vmName, projectDir)
	vmDir, err := qemu.StartExistingVM(vmName)
	if err != nil {
		return err
	}
	msg := fmt.Sprintf("started VM %s (%s)", vmName, vmDir)
	if format == "text" {
		fmt.Println(msg)
		return nil
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(map[string]any{
		"ok": true, "implementation": "go", "vm_name": vmName, "vm_dir": vmDir, "message": msg,
	})
}

func cmdStopVM(args []string) error {
	format := "json"
	force := false
	timeout := vmstop.DefaultTimeout
	vmName := ""
	projectDir := ""
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--force":
			force = true
		case a == "--timeout":
			if i+1 >= len(args) {
				return fmt.Errorf("--timeout requires seconds")
			}
			i++
			n, err := strconv.Atoi(args[i])
			if err != nil || n <= 0 {
				return fmt.Errorf("--timeout requires a positive number of seconds, got %q", args[i])
			}
			timeout = time.Duration(n) * time.Second
		case a == "--format":
			if i+1 >= len(args) {
				return fmt.Errorf("--format requires json or text")
			}
			i++
			format = args[i]
		case a == "--format=json":
			format = "json"
		case a == "--format=text":
			format = "text"
		case a == "--vm-name":
			if i+1 >= len(args) {
				return fmt.Errorf("--vm-name requires a name")
			}
			i++
			vmName = args[i]
		case strings.HasPrefix(a, "--vm-name="):
			vmName = strings.TrimPrefix(a, "--vm-name=")
		case a == "--project" || a == "-C":
			if i+1 >= len(args) {
				return fmt.Errorf("--project requires a path")
			}
			i++
			projectDir = args[i]
		default:
			return fmt.Errorf("unknown flag %s", a)
		}
	}
	vmName = project.ResolveVMName(vmName, projectDir)
	// Without --force, Windows is asked to shut down first: cutting the power loses
	// unsaved data and, repeated, sends Windows into Automatic Repair.
	how := "power cut (--force)"
	clean := false
	if !force {
		fmt.Fprintf(os.Stderr, "Shutting down Windows in %s (up to %s; --force cuts the power at once)…\n", vmName, timeout)
		res, gerr := vmstop.Graceful(vmName, vmstop.Options{Timeout: timeout})
		switch {
		case gerr == nil && res.Method == vmstop.MethodNotRunning:
			how = "was not running"
			clean = true
		case gerr == nil:
			how = fmt.Sprintf("clean shutdown via %s in %s", res.Method, res.Elapsed.Round(time.Second))
			clean = true
		case errors.Is(gerr, vmstop.ErrTimeout):
			how = fmt.Sprintf("Windows did not shut down within %s: power cut", timeout)
			fmt.Fprintf(os.Stderr, "warning: %s\n", how)
		default:
			how = fmt.Sprintf("could not ask Windows to shut down (%v): power cut", gerr)
			fmt.Fprintf(os.Stderr, "warning: %s\n", how)
		}
	}
	// Reaps QEMU if it is still there and clears the pid file and sockets.
	if err := qemu.StopVM(vmName, force); err != nil {
		return err
	}
	msg := fmt.Sprintf("stopped VM %s (%s)", vmName, how)
	if format == "text" {
		fmt.Println(msg)
		return nil
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(map[string]any{
		"ok": true, "implementation": "go", "vm_name": vmName, "force": force,
		"clean_shutdown": clean, "message": msg,
	})
}

func cmdVMStatus(args []string) error {
	format := "json"
	probe := true
	vmName := ""
	projectDir := ""
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--no-probe":
			probe = false
		case a == "--format":
			if i+1 >= len(args) {
				return fmt.Errorf("--format requires json or text")
			}
			i++
			format = args[i]
		case a == "--format=json":
			format = "json"
		case a == "--format=text":
			format = "text"
		case a == "--vm-name":
			if i+1 >= len(args) {
				return fmt.Errorf("--vm-name requires a name")
			}
			i++
			vmName = args[i]
		case strings.HasPrefix(a, "--vm-name="):
			vmName = strings.TrimPrefix(a, "--vm-name=")
		case a == "--project" || a == "-C":
			if i+1 >= len(args) {
				return fmt.Errorf("--project requires a path")
			}
			i++
			projectDir = args[i]
		default:
			return fmt.Errorf("unknown flag %s", a)
		}
	}
	vmName = project.ResolveVMName(vmName, projectDir)
	vmDir, state, err := qemu.InspectVM(vmName)
	if err != nil {
		return err
	}
	payload := map[string]any{
		"ok": true, "implementation": "go", "vm_name": vmName, "vm_dir": vmDir, "state": state,
	}
	if probe && state == qemu.VMRunning {
		chk := agent.CheckGuest(vmDir, 3*time.Second)
		payload["guest"] = chk
	}
	if format == "text" {
		fmt.Printf("%s\t%s\t%s\n", vmName, state, vmDir)
		return nil
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(payload)
}

func cmdCheckGuest(args []string) error {
	format := "json"
	vmName := ""
	projectDir := ""
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--format":
			if i+1 >= len(args) {
				return fmt.Errorf("--format requires json or text")
			}
			i++
			format = args[i]
		case a == "--format=json":
			format = "json"
		case a == "--format=text":
			format = "text"
		case a == "--vm-name":
			if i+1 >= len(args) {
				return fmt.Errorf("--vm-name requires a name")
			}
			i++
			vmName = args[i]
		case strings.HasPrefix(a, "--vm-name="):
			vmName = strings.TrimPrefix(a, "--vm-name=")
		case a == "--project" || a == "-C":
			if i+1 >= len(args) {
				return fmt.Errorf("--project requires a path")
			}
			i++
			projectDir = args[i]
		default:
			return fmt.Errorf("unknown flag %s", a)
		}
	}
	vmName = project.ResolveVMName(vmName, projectDir)
	vmDir, err := paths.QemuVMDir(vmName)
	if err != nil {
		return err
	}
	res := agent.CheckGuest(vmDir, 5*time.Second)
	if format == "text" {
		fmt.Printf("check-guest ok=%v health=%v ready=%v\n", res.OK, res.Health, res.Ready)
		if res.Error != "" {
			fmt.Fprintln(os.Stderr, res.Error)
		}
		if !res.OK {
			return fmt.Errorf("check-guest failed")
		}
		return nil
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(res); err != nil {
		return err
	}
	if !res.OK {
		return fmt.Errorf("check-guest failed")
	}
	return nil
}

func cmdGuestBootDiag(args []string) error {
	var vt vmTarget
	for i := 0; i < len(args); i++ {
		a := args[i]
		if ok, err := handleVMTargetFlag(a, args, &i, &vt); ok {
			if err != nil {
				return err
			}
			continue
		}
		return fmt.Errorf("unknown flag %s\nusage: fenpod guest-boot-diag [--vm-name NAME|--project DIR]", a)
	}
	vmName := vt.resolve()
	vmDir, err := paths.QemuVMDir(vmName)
	if err != nil {
		return err
	}
	c, err := agent.ClientForVMDir(vmDir)
	if err != nil {
		return err
	}
	run := c.RunTask("fenpod.guest-boot-diag", map[string]any{}, 120*time.Second)
	payload := map[string]any{
		"ok": run.OK, "implementation": "go", "backend": "agent",
		"vm_name": vmName, "exit_code": run.ExitCode, "error": run.Error, "data": run.Data,
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(payload); err != nil {
		return err
	}
	if !run.OK {
		if run.Error != "" {
			return fmt.Errorf("guest-boot-diag failed: %s", run.Error)
		}
		return fmt.Errorf("guest-boot-diag failed")
	}
	return nil
}

func cmdResume(args []string) error {
	format := "json"
	applyRec := false
	projectDir := ""
	vmName := ""
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--apply":
			applyRec = true
		case a == "--no-interactive":
			// default for Go — accepted for Python flag parity
		case a == "--format":
			if i+1 >= len(args) {
				return fmt.Errorf("--format requires json or text")
			}
			i++
			format = args[i]
		case a == "--format=json":
			format = "json"
		case a == "--format=text":
			format = "text"
		case a == "--json":
			format = "json"
		case a == "--project" || a == "-C":
			if i+1 >= len(args) {
				return fmt.Errorf("--project requires a path")
			}
			i++
			projectDir = args[i]
		case a == "--vm-name":
			if i+1 >= len(args) {
				return fmt.Errorf("--vm-name requires a name")
			}
			i++
			vmName = args[i]
		default:
			return fmt.Errorf("unknown flag %s", a)
		}
	}
	harness := ""
	if root, err := paths.ResolveHarnessRoot(""); err == nil {
		harness = root
	}
	res := resume.Collect(resume.Options{
		VMName: vmName, ProjectDir: projectDir, HarnessRoot: harness, ProbeGuest: true,
	})
	if applyRec {
		switch res.Recommendation.Action {
		case "automate":
			skip := false
			if v, ok := res.Recommendation.AutomateKW["skip_create"].(bool); ok {
				skip = v
			}
			auto := automate.Run(automate.Options{
				SkipCreate: skip, ProjectDir: projectDir, HarnessRoot: harness, VMName: res.Snapshot.VMName,
			})
			payload := map[string]any{"resume": res, "applied": auto}
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			if err := enc.Encode(payload); err != nil {
				return err
			}
			if !auto.OK {
				return fmt.Errorf("%s", auto.Status)
			}
			return nil
		case "create-vm":
			return fmt.Errorf("resume --apply recommends create-vm; run create-vm with a repacked ISO (not auto-applied)")
		default:
			return fmt.Errorf("resume --apply: no automate action (%s)", res.Recommendation.Label)
		}
	}
	if format == "text" {
		fmt.Printf("vm=%s state=%s exists=%v running=%v\n",
			res.Snapshot.VMName, res.Snapshot.VMState, res.Snapshot.VMExists, res.Snapshot.VMRunning)
		fmt.Printf("recommend: %s\n", res.Recommendation.Label)
		return nil
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(res)
}

func cmdListVMs(args []string) error {
	format := "json"
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--format":
			if i+1 >= len(args) {
				return fmt.Errorf("--format requires json or text")
			}
			i++
			format = args[i]
		case a == "--format=json":
			format = "json"
		case a == "--format=text":
			format = "text"
		default:
			return fmt.Errorf("unknown flag %s", a)
		}
	}
	vms, err := qemu.ListVMs()
	if err != nil {
		return err
	}
	if format == "text" {
		if len(vms) == 0 {
			fmt.Println("(no VMs in ~/.fenpod/qemu)")
			return nil
		}
		for _, v := range vms {
			fmt.Printf("%s\t%s\t%s\n", v.Name, v.State, v.Dir)
		}
		return nil
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(map[string]any{"ok": true, "implementation": "go", "vms": vms})
}

func cmdImage(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: fenpod image list|list-local|local|show|recommend|guide|repack|resolve|resolve-index|search|download|download-recommended|verify|check-update|releases|fetch-manifest|install-browser|prune-repacked|pick-iso|research-releases|analyze-iso-drop")
	}
	switch args[0] {
	case "pick-iso":
		return cmdImagePickISO(args[1:])
	case "research-releases":
		if h, ok := ext.LookupHostCLI("image research-releases"); ok {
			return h(args[1:])
		}
		return errors.New(proRequiredMsg("fenpod image research-releases (browser-driven Microsoft release research)"))
	case "analyze-iso-drop":
		return maintainerCLI("image analyze-iso-drop", args[1:])
	case "list":
		return cmdImageList(args[1:])
	case "list-local":
		return cmdImageListLocal(args[1:])
	case "local":
		return cmdImageLocal(args[1:])
	case "show":
		return cmdImageShow(args[1:])
	case "recommend":
		return cmdImageRecommend(args[1:])
	case "guide":
		return cmdImageGuide(args[1:])
	case "repack":
		return cmdImageRepack(args[1:])
	case "resolve":
		return cmdImageResolve(args[1:])
	case "resolve-index":
		return cmdImageResolveIndex(args[1:])
	case "search":
		return cmdSearch(append([]string{"--images-only"}, args[1:]...))
	case "download":
		return cmdImageDownload(args[1:])
	case "download-recommended":
		return cmdImageDownloadRecommended(args[1:])
	case "verify":
		return cmdImageVerify(args[1:])
	case "check-update":
		return cmdImageCheckUpdate(args[1:])
	case "releases":
		return cmdImageReleases(args[1:])
	case "fetch-manifest":
		return cmdImageFetchManifest(args[1:])
	case "install-browser":
		if h, ok := ext.LookupHostCLI("image install-browser"); ok && edition.IsPro() {
			return h(args[1:])
		}
		return errors.New(proRequiredMsg("fenpod image install-browser (Chrome/Chromium check for the ISO browser fallback)"))
	case "prune-repacked":
		return cmdImagePruneRepacked(args[1:])
	default:
		return fmt.Errorf("usage: fenpod image list|list-local|local|show|recommend|guide|repack|resolve|resolve-index|search|download|download-recommended|verify|check-update|releases|fetch-manifest|install-browser|prune-repacked|pick-iso|research-releases|analyze-iso-drop")
	}
}

func cmdImageCheckUpdate(args []string) error {
	format := "text"
	allPlatforms := false
	localISO := ""
	manifest := ""
	imageID := ""
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--format":
			if i+1 >= len(args) {
				return fmt.Errorf("--format requires json or text")
			}
			i++
			format = args[i]
		case a == "--format=json" || a == "--json":
			format = "json"
		case a == "--format=text":
			format = "text"
		case a == "--all-platforms":
			allPlatforms = true
		case a == "--local-iso":
			if i+1 >= len(args) {
				return fmt.Errorf("--local-iso requires a path")
			}
			i++
			localISO = args[i]
		case a == "--manifest" || a == "--local-manifest":
			if a == "--manifest" {
				if i+1 >= len(args) {
					return fmt.Errorf("--manifest requires a path")
				}
				i++
				manifest = args[i]
			}
		case a == "--download" || a == "--no-interactive":
			// acknowledged; --download not auto-run in Go yet (print hint instead)
		case !strings.HasPrefix(a, "-"):
			imageID = a
		default:
			return fmt.Errorf("unknown flag %s\nusage: fenpod image check-update [image-id] [--all-platforms] [--local-iso PATH] [--format json|text]", a)
		}
	}
	if allPlatforms {
		reports, err := imagedl.CheckGuestPlatformUpdates(manifest, nil)
		if err != nil {
			return err
		}
		if format == "json" {
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			return enc.Encode(map[string]any{"ok": true, "implementation": "go", "platforms": reports})
		}
		hadError := false
		for _, report := range reports {
			if report.Skipped != "" {
				fmt.Printf("%s: no local ISO (skipped)\n", report.ImageID)
				continue
			}
			fmt.Printf("%s: %s\n", report.ImageID, report.LocalISO)
			if report.Error != "" {
				fmt.Fprintf(os.Stderr, "  %s\n", report.Error)
				hadError = true
				continue
			}
			printUpdateReportText(report)
		}
		if hadError {
			return fmt.Errorf("one or more platform checks failed")
		}
		return nil
	}
	if strings.TrimSpace(imageID) == "" {
		return fmt.Errorf("usage: fenpod image check-update <image-id>|--all-platforms [--local-iso PATH]")
	}
	isoPath := localISO
	if isoPath == "" {
		p, err := imagedl.ResolveSelectedLocalISO(imageID)
		if err != nil {
			return fmt.Errorf("No local ISO found — pass --local-iso or add one under iso-drop/: %w", err)
		}
		isoPath = p
	}
	report, err := imagedl.CheckImageUpdateAvailable(manifest, imageID, isoPath)
	if err != nil {
		return err
	}
	if format == "json" {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(map[string]any{"ok": true, "implementation": "go", "report": report})
	}
	fmt.Printf("%s: %s\n", report.ImageID, report.LocalISO)
	if report.Error != "" {
		return fmt.Errorf("%s", report.Error)
	}
	printUpdateReportText(report)
	return nil
}

func printUpdateReportText(report imagedl.UpdateReport) {
	if report.DownloadStrategy == "direct_fwlink" {
		local, remote := int64(0), int64(0)
		if report.LocalSizeBytes != nil {
			local = *report.LocalSizeBytes
		}
		if report.RemoteSizeBytes != nil {
			remote = *report.RemoteSizeBytes
		}
		fmt.Printf("  size local=%d remote=%d\n", local, remote)
	} else {
		local, latest := 0, 0
		if report.LocalBuild != nil {
			local = *report.LocalBuild
		}
		if report.LatestBuild != nil {
			latest = *report.LatestBuild
		}
		fmt.Printf("  build local=%d latest=%d (%s)\n", local, latest, report.LatestRelease)
	}
	if report.UpdateAvailable != nil && *report.UpdateAvailable {
		fmt.Printf("  update available — run: fenpod image download %s --force\n", report.ImageID)
	} else if report.UpdateAvailable != nil {
		fmt.Println("  up to date")
	}
}

func cmdImageLocal(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: fenpod image local list|sync|use …")
	}
	switch args[0] {
	case "list":
		return cmdImageLocalList(args[1:])
	case "sync":
		return cmdImageLocalSync(args[1:])
	case "use":
		return cmdImageLocalUse(args[1:])
	default:
		return fmt.Errorf("usage: fenpod image local list|sync|use …")
	}
}

func cmdImageLocalList(args []string) error {
	format := "json"
	imageID := ""
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--format":
			if i+1 >= len(args) {
				return fmt.Errorf("--format requires json or text")
			}
			i++
			format = args[i]
		case a == "--format=json":
			format = "json"
		case a == "--format=text":
			format = "text"
		case !strings.HasPrefix(a, "-"):
			imageID = a
		default:
			return fmt.Errorf("unknown flag %s", a)
		}
	}
	res, err := imagedl.ListLocalISOCatalog(imageID)
	if err != nil {
		return err
	}
	if format == "text" {
		fmt.Printf("catalog: %s\n", res.CatalogPath)
		for _, inst := range res.Installs {
			mark := " "
			if inst.Selected {
				mark = "→"
			}
			fmt.Printf("%s %s: %s (build %d)\n", mark, inst.ImageID, inst.Filename, inst.BuildMajor)
		}
		return nil
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(res)
}

func cmdImageLocalSync(args []string) error {
	format := "json"
	for _, a := range args {
		switch a {
		case "--format=text":
			format = "text"
		case "--format=json":
			format = "json"
		case "--format":
			return fmt.Errorf("use --format=json|text")
		default:
			return fmt.Errorf("unknown flag %s", a)
		}
	}
	res, err := imagedl.SyncLocalISOCatalog()
	if err != nil {
		return err
	}
	if format == "text" {
		fmt.Printf("synced %d install(s) → %s\n", len(res.Installs), res.CatalogPath)
		return nil
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(res)
}

func cmdImageLocalUse(args []string) error {
	format := "json"
	imageID := ""
	filename := ""
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--file":
			if i+1 >= len(args) {
				return fmt.Errorf("--file requires a filename")
			}
			i++
			filename = args[i]
		case a == "--format":
			if i+1 >= len(args) {
				return fmt.Errorf("--format requires json or text")
			}
			i++
			format = args[i]
		case a == "--format=json":
			format = "json"
		case a == "--format=text":
			format = "text"
		case !strings.HasPrefix(a, "-"):
			imageID = a
		default:
			return fmt.Errorf("unknown flag %s", a)
		}
	}
	path, err := imagedl.UseLocalISO(imageID, filename)
	if err != nil {
		return err
	}
	payload := map[string]any{
		"ok": true, "implementation": "go", "image_id": imageID,
		"filename": filename, "path": path,
	}
	if format == "text" {
		fmt.Println(path)
		return nil
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(payload)
}

func cmdImageVerify(args []string) error {
	format := "json"
	imageID := ""
	isoPath := ""
	manifest := ""
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--iso":
			if i+1 >= len(args) {
				return fmt.Errorf("--iso requires a path")
			}
			i++
			isoPath = args[i]
		case a == "--manifest":
			if i+1 >= len(args) {
				return fmt.Errorf("--manifest requires a path")
			}
			i++
			manifest = args[i]
		case a == "--format":
			if i+1 >= len(args) {
				return fmt.Errorf("--format requires json or text")
			}
			i++
			format = args[i]
		case a == "--format=json":
			format = "json"
		case a == "--format=text":
			format = "text"
		case !strings.HasPrefix(a, "-"):
			imageID = a
		default:
			return fmt.Errorf("unknown flag %s", a)
		}
	}
	if imageID == "" {
		rec, err := imagedl.Recommend(manifest)
		if err != nil {
			return err
		}
		imageID = rec.RecommendedID
	}
	rep, err := imagedl.VerifyLocalISO(imageID, isoPath, manifest)
	if format == "text" {
		if err != nil {
			fmt.Println(rep.Message)
			return err
		}
		fmt.Printf("verified: %s\n", rep.Path)
		if rep.BuildMajor > 0 {
			fmt.Printf("  build: %d\n", rep.BuildMajor)
		}
		fmt.Printf("  size: %d\n", rep.SizeBytes)
		return nil
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if encErr := enc.Encode(rep); encErr != nil {
		return encErr
	}
	return err
}

func cmdImageDownloadRecommended(args []string) error {
	format := "json"
	force := false
	skipVerify := false
	manifest := ""
	var guided []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--force":
			force = true
		case a == "--skip-verify":
			skipVerify = true
		case a == "--interactive" || a == "--manual":
			guided = append(guided, a)
		case a == "--manifest":
			if i+1 >= len(args) {
				return fmt.Errorf("--manifest requires a path")
			}
			i++
			manifest = args[i]
		case a == "--format":
			if i+1 >= len(args) {
				return fmt.Errorf("--format requires json or text")
			}
			i++
			format = args[i]
		case a == "--format=json":
			format = "json"
		case a == "--format=text":
			format = "text"
		default:
			return fmt.Errorf("unknown flag %s\nusage: fenpod image download-recommended [--force] [--skip-verify] [--interactive|--manual] [--manifest PATH] [--format json|text]", a)
		}
	}
	rec, err := imagedl.Recommend(manifest)
	if err != nil {
		return err
	}
	dlArgs := []string{rec.RecommendedID, "--format", format}
	if force {
		dlArgs = append(dlArgs, "--force")
	}
	if skipVerify {
		dlArgs = append(dlArgs, "--skip-verify")
	}
	if manifest != "" {
		dlArgs = append(dlArgs, "--manifest", manifest)
	}
	dlArgs = append(dlArgs, guided...)
	return cmdImageDownload(dlArgs)
}

func cmdImageFetchManifest(args []string) error {
	writeLocal := false
	format := "json"
	for _, a := range args {
		switch a {
		case "--write-local":
			writeLocal = true
		case "--format=text":
			format = "text"
		case "--format=json":
			format = "json"
		default:
			return fmt.Errorf("unknown flag %s\nusage: fenpod image fetch-manifest [--write-local]", a)
		}
	}
	res := maintenance.UpdateManifests(maintenance.UpdateOptions{
		ImagesOnly: true, WriteLocal: writeLocal,
	})
	if format == "text" {
		fmt.Println(res.Message)
		if res.ImageManifestPath != "" {
			fmt.Printf("  path: %s\n", res.ImageManifestPath)
		}
		if !res.OK {
			return fmt.Errorf("image fetch-manifest failed")
		}
		return nil
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(res); err != nil {
		return err
	}
	if !res.OK {
		return fmt.Errorf("image fetch-manifest failed")
	}
	return nil
}

func cmdImageRepack(args []string) error {
	format := "json"
	dryRun := false
	force := false
	attendedMinimal := false
	sourceISO := ""
	unattendPath := ""
	virtioISO := ""
	driverTree := ""
	cacheDir := ""
	provisioning := ""
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--dry-run":
			dryRun = true
		case a == "--force":
			force = true
		case a == "--attended-minimal" || a == "--attended":
			attendedMinimal = true
		case a == "--format":
			if i+1 >= len(args) {
				return fmt.Errorf("--format requires json or text")
			}
			i++
			format = args[i]
		case a == "--format=json":
			format = "json"
		case a == "--format=text":
			format = "text"
		case a == "--source-iso" || a == "--windows-iso":
			if i+1 >= len(args) {
				return fmt.Errorf("%s requires a path", a)
			}
			i++
			sourceISO = args[i]
		case a == "--unattend":
			if i+1 >= len(args) {
				return fmt.Errorf("--unattend requires a path")
			}
			i++
			unattendPath = args[i]
		case a == "--virtio-iso":
			if i+1 >= len(args) {
				return fmt.Errorf("--virtio-iso requires a path")
			}
			i++
			virtioISO = args[i]
		case a == "--driver-tree":
			if i+1 >= len(args) {
				return fmt.Errorf("--driver-tree requires a path")
			}
			i++
			driverTree = args[i]
		case a == "--cache-dir":
			if i+1 >= len(args) {
				return fmt.Errorf("--cache-dir requires a path")
			}
			i++
			cacheDir = args[i]
		case a == "--provisioning-staging":
			if i+1 >= len(args) {
				return fmt.Errorf("--provisioning-staging requires a path")
			}
			i++
			provisioning = args[i]
		default:
			return fmt.Errorf(
				"unknown flag %s\nusage: fenpod image repack --source-iso <retail.iso> [--unattend XML|--attended-minimal] [--virtio-iso PATH]",
				a,
			)
		}
	}
	if sourceISO == "" {
		return fmt.Errorf("usage: fenpod image repack --source-iso <retail.iso> [--unattend XML|--attended-minimal]")
	}
	if !attendedMinimal && unattendPath == "" {
		return fmt.Errorf("usage: fenpod image repack --source-iso <retail.iso> --unattend <Autounattend.xml> (or --attended-minimal)")
	}
	if cacheDir == "" {
		var err error
		cacheDir, err = repack.DefaultCacheDir()
		if err != nil {
			return err
		}
	}
	if virtioISO == "" && driverTree == "" {
		virtioISO = repack.ResolveVirtioISO("", cacheDir)
	}
	// Match EnsureRepackedInstallISO fingerprint inputs (driver tree from virtio when unset).
	if driverTree == "" && virtioISO != "" {
		guestTree := filepath.Join(cacheDir, "virtio-win-driver-tree")
		if tree, err := repack.EnsureDriverTreeFromVirtioISO(virtioISO, guestTree); err == nil {
			driverTree = tree
		}
	}
	if dryRun {
		var fp string
		var err error
		if attendedMinimal {
			fp, err = repack.MinimalFingerprint(sourceISO, driverTree, provisioning)
		} else {
			fp, err = repack.Fingerprint(sourceISO, unattendPath, driverTree, provisioning)
		}
		if err != nil {
			return err
		}
		out := repack.CachePath(cacheDir, fp, attendedMinimal)
		payload := map[string]any{
			"ok": true, "dry_run": true, "implementation": "go",
			"fingerprint": fp, "output_iso": out, "cache_dir": cacheDir,
			"source_iso": sourceISO, "unattend": unattendPath,
			"attended_minimal": attendedMinimal,
			"virtio_iso":       virtioISO, "driver_tree": driverTree,
		}
		if format == "text" {
			fmt.Printf("would repack fingerprint=%s → %s\n", fp, out)
			return nil
		}
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(payload)
	}
	opts := repack.Options{
		SourceISO:           sourceISO,
		AutounattendXML:     unattendPath,
		CacheDir:            cacheDir,
		VirtioISO:           virtioISO,
		DriverTree:          driverTree,
		ProvisioningStaging: provisioning,
		Force:               force,
	}
	var res *repack.Result
	var err error
	if attendedMinimal {
		res, err = repack.EnsureMinimalRepackedInstallISO(opts)
	} else {
		res, err = repack.EnsureRepackedInstallISO(opts)
	}
	if err != nil {
		return err
	}
	if format == "text" {
		if res.Cached {
			fmt.Printf("cached %s\n", res.ISOPath)
		} else {
			fmt.Printf("built %s\n", res.ISOPath)
		}
		return nil
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(map[string]any{
		"ok": true, "implementation": "go",
		"iso_path": res.ISOPath, "fingerprint": res.Fingerprint,
		"cached": res.Cached, "removed_superseded": res.Removed,
		"metadata": res.Metadata,
	})
}

func cmdImageRecommend(args []string) error {
	format := "json"
	manifest := ""
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--format":
			if i+1 >= len(args) {
				return fmt.Errorf("--format requires json or text")
			}
			i++
			format = args[i]
		case a == "--format=json":
			format = "json"
		case a == "--format=text":
			format = "text"
		case a == "--manifest":
			if i+1 >= len(args) {
				return fmt.Errorf("--manifest requires a path")
			}
			i++
			manifest = args[i]
		default:
			return fmt.Errorf("unknown flag %s", a)
		}
	}
	res, err := imagedl.Recommend(manifest)
	if err != nil {
		return err
	}
	if format == "text" {
		fmt.Println(res.RecommendedID)
		return nil
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(res)
}

func cmdImageGuide(args []string) error {
	format := "text"
	manifest := ""
	imageID := ""
	brief := false
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--brief":
			brief = true
		case a == "--format":
			if i+1 >= len(args) {
				return fmt.Errorf("--format requires json or text")
			}
			i++
			format = args[i]
		case a == "--format=json":
			format = "json"
		case a == "--format=text":
			format = "text"
		case a == "--manifest":
			if i+1 >= len(args) {
				return fmt.Errorf("--manifest requires a path")
			}
			i++
			manifest = args[i]
		case a == "--image-id":
			if i+1 >= len(args) {
				return fmt.Errorf("--image-id requires an id")
			}
			i++
			imageID = args[i]
		case !strings.HasPrefix(a, "-"):
			imageID = a
		default:
			return fmt.Errorf("unknown flag %s", a)
		}
	}
	res, err := imagedl.Guide(imageID, manifest, brief)
	if err != nil {
		return err
	}
	if format == "json" {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(res)
	}
	fmt.Print(res.Text)
	return nil
}

func cmdManual(args []string) error {
	format := "text"
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--format":
			if i+1 >= len(args) {
				return fmt.Errorf("--format requires json or text")
			}
			i++
			format = args[i]
		case a == "--format=json":
			format = "json"
		case a == "--format=text":
			format = "text"
		default:
			return fmt.Errorf("unknown flag %s", a)
		}
	}
	if format == "json" {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(map[string]any{
			"ok": true, "implementation": "go", "commands": manual.Commands(), "text": manual.Text(),
		})
	}
	fmt.Print(manual.Text())
	return nil
}

func cmdHost(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: fenpod host legal|status|install …")
	}
	switch args[0] {
	case "legal":
		return cmdHostLegal(args[1:])
	case "status":
		return cmdHostStatus(args[1:])
	case "install":
		return cmdHostInstall(args[1:])
	default:
		return fmt.Errorf("usage: fenpod host legal|status|install …")
	}
}

func cmdHostInstall(args []string) error {
	format := "json"
	toolID := "qemu"
	dryRun := false
	yes := false
	force := false
	var acceptIDs []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--dry-run":
			dryRun = true
		case a == "--yes" || a == "-y":
			yes = true
		case a == "--force":
			force = true
		case a == "--accept-license":
			if i+1 >= len(args) {
				return fmt.Errorf("--accept-license requires a document id")
			}
			i++
			acceptIDs = append(acceptIDs, args[i])
		case a == "--format":
			if i+1 >= len(args) {
				return fmt.Errorf("--format requires json or text")
			}
			i++
			format = args[i]
		case a == "--format=json":
			format = "json"
		case a == "--format=text":
			format = "text"
		case !strings.HasPrefix(a, "-"):
			toolID = a
		default:
			return fmt.Errorf("unknown flag %s\nusage: fenpod host install <tool-id> [--dry-run] [--yes] [--force]", a)
		}
	}
	cat, err := loadHostCatalog()
	if err != nil {
		return err
	}
	platform := catalog.HostPlatformFromRaw(runtime.GOOS, runtime.GOARCH)
	tool, err := catalog.ResolveHostTool(cat, toolID, platform)
	if err != nil {
		return err
	}
	res, err := hostinstall.Run(cat, tool, hostinstall.RunOpts{
		DryRun: dryRun, Yes: yes, Force: force, AcceptLicenseIDs: acceptIDs,
	})
	if format == "text" {
		fmt.Printf("host install %s: %s — %s\n", res.ToolID, res.Status, res.Message)
		if res.Install != nil && res.Install.Command != "" {
			fmt.Printf("  command: %s\n", res.Install.Command)
		}
		if err != nil {
			return err
		}
		return nil
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if encErr := enc.Encode(res); encErr != nil {
		return encErr
	}
	return err
}

func cmdHostLegal(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: fenpod host legal show|accept|list")
	}
	switch args[0] {
	case "show":
		return cmdHostLegalShow(args[1:])
	case "accept":
		return cmdHostLegalAccept(args[1:])
	case "list":
		return cmdHostLegalList(args[1:])
	default:
		return fmt.Errorf("usage: fenpod host legal show|accept|list")
	}
}

func loadHostCatalog() (map[string]any, error) {
	root, err := paths.ResolveHarnessRoot("")
	if err != nil {
		return nil, err
	}
	return catalog.ReadFile(paths.CatalogLocalPath(root))
}

func cmdHostLegalShow(args []string) error {
	format := "text"
	toolID := "qemu"
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--format":
			if i+1 >= len(args) {
				return fmt.Errorf("--format requires json or text")
			}
			i++
			format = args[i]
		case a == "--format=json":
			format = "json"
		case a == "--format=text":
			format = "text"
		case !strings.HasPrefix(a, "-"):
			toolID = a
		default:
			return fmt.Errorf("unknown flag %s", a)
		}
	}
	cat, err := loadHostCatalog()
	if err != nil {
		return err
	}
	tool, err := catalog.ResolveHostTool(cat, toolID, catalog.HostPlatformFromRaw(runtime.GOOS, runtime.GOARCH))
	if err != nil {
		return err
	}
	legal := hostlegal.NormalizeBlock(tool.Legal)
	installURL := ""
	if tool.Install != nil {
		if u, ok := tool.Install["install_url"].(string); ok {
			installURL = strings.TrimSpace(u)
		}
	}
	text := hostlegal.FormatText(tool.ToolID, tool.DisplayName, legal, installURL)
	if format == "json" {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(map[string]any{
			"ok": true, "implementation": "go",
			"tool_id": tool.ToolID, "display_name": tool.DisplayName,
			"legal": tool.Legal, "text": text,
		})
	}
	fmt.Print(text)
	return nil
}

func cmdHostLegalAccept(args []string) error {
	format := "json"
	toolID := "qemu"
	yes := false
	var acceptIDs []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--yes" || a == "-y":
			yes = true
		case a == "--accept-license":
			if i+1 >= len(args) {
				return fmt.Errorf("--accept-license requires a document id")
			}
			i++
			acceptIDs = append(acceptIDs, args[i])
		case strings.HasPrefix(a, "--accept-license="):
			acceptIDs = append(acceptIDs, strings.TrimPrefix(a, "--accept-license="))
		case a == "--format":
			if i+1 >= len(args) {
				return fmt.Errorf("--format requires json or text")
			}
			i++
			format = args[i]
		case a == "--format=json":
			format = "json"
		case a == "--format=text":
			format = "text"
		case !strings.HasPrefix(a, "-"):
			toolID = a
		default:
			return fmt.Errorf("unknown flag %s", a)
		}
	}
	cat, err := loadHostCatalog()
	if err != nil {
		return err
	}
	digest, err := hostlegal.CatalogManifestSHA256(cat)
	if err != nil {
		return err
	}
	tool, err := catalog.ResolveHostTool(cat, toolID, catalog.HostPlatformFromRaw(runtime.GOOS, runtime.GOARCH))
	if err != nil {
		return err
	}
	legal := hostlegal.NormalizeBlock(tool.Legal)
	if err := hostlegal.EnsureAcceptance(tool.ToolID, legal, digest, hostlegal.EnsureOpts{
		Yes: yes, AcceptLicenseIDs: acceptIDs,
	}); err != nil {
		return err
	}
	msg := "no acceptance required"
	if hostlegal.AcceptanceRequired(legal) {
		msg = "license acceptance recorded"
	}
	if format == "text" {
		fmt.Println(msg)
		return nil
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(map[string]any{
		"ok": true, "implementation": "go", "tool_id": tool.ToolID,
		"manifest_sha256": digest, "message": msg,
		"path": hostlegal.AcceptancesPath(),
	})
}

func cmdHostLegalList(args []string) error {
	format := "json"
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--format":
			if i+1 >= len(args) {
				return fmt.Errorf("--format requires json or text")
			}
			i++
			format = args[i]
		case a == "--format=json":
			format = "json"
		case a == "--format=text":
			format = "text"
		default:
			return fmt.Errorf("unknown flag %s", a)
		}
	}
	path := hostlegal.AcceptancesPath()
	rows := hostlegal.ListAcceptances(path)
	if format == "text" {
		if len(rows) == 0 {
			fmt.Printf("No acceptances at %s\n", path)
			return nil
		}
		fmt.Println(path)
		for _, r := range rows {
			fmt.Printf("%s  %s  %s  %s\n", r.ToolID, r.DocumentID, r.AcceptedAt, r.Method)
		}
		return nil
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(map[string]any{
		"ok": true, "implementation": "go", "path": path, "acceptances": rows,
	})
}

func cmdHostStatus(args []string) error {
	format := "json"
	toolID := "qemu"
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--format":
			if i+1 >= len(args) {
				return fmt.Errorf("--format requires json or text")
			}
			i++
			format = args[i]
		case a == "--format=json":
			format = "json"
		case a == "--format=text":
			format = "text"
		case !strings.HasPrefix(a, "-"):
			toolID = a
		default:
			return fmt.Errorf("unknown flag %s", a)
		}
	}
	cat, err := loadHostCatalog()
	if err != nil {
		return err
	}
	platform := catalog.HostPlatformFromRaw(runtime.GOOS, runtime.GOARCH)
	tool, err := catalog.ResolveHostTool(cat, toolID, platform)
	if err != nil {
		return err
	}
	det := hostdetect.Detect(tool.ToolID, tool.Detect, tool.MinVersion, hostdetect.Options{})
	payload := map[string]any{
		"ok":               true,
		"implementation":   "go",
		"tool_id":          tool.ToolID,
		"display_name":     tool.DisplayName,
		"installed":        det.Installed,
		"version":          det.Version,
		"detail":           det.Detail,
		"host_profile_key": tool.HostPlatform.ProfileKey,
		"provider":         tool.Provider,
	}
	if format == "text" {
		state := "missing"
		if det.Installed {
			state = "installed"
		}
		fmt.Printf("%s (%s): %s\n", tool.DisplayName, tool.ToolID, state)
		if det.Version != "" {
			fmt.Printf("  version: %s\n", det.Version)
		}
		fmt.Printf("  detail: %s\n", det.Detail)
		fmt.Printf("  host_profile: %s\n", tool.HostPlatform.ProfileKey)
		return nil
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(payload)
}

func cmdImageShow(args []string) error {
	format := "json"
	manifest := ""
	id := ""
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--format":
			if i+1 >= len(args) {
				return fmt.Errorf("--format requires json or text")
			}
			i++
			format = args[i]
		case a == "--format=json":
			format = "json"
		case a == "--format=text":
			format = "text"
		case a == "--manifest":
			if i+1 >= len(args) {
				return fmt.Errorf("--manifest requires a path")
			}
			i++
			manifest = args[i]
		case a == "--local-manifest":
			// local path resolution only today
		case !strings.HasPrefix(a, "-"):
			id = a
		default:
			return fmt.Errorf("unknown flag %s\nusage: fenpod image show <image-id> [--format json|text]", a)
		}
	}
	if strings.TrimSpace(id) == "" {
		return fmt.Errorf("usage: fenpod image show <image-id> [--format json|text]")
	}
	listing, err := imagedl.ListManifestImages(manifest)
	if err != nil {
		return err
	}
	key := strings.ToLower(strings.TrimSpace(id))
	for _, img := range listing.Images {
		if strings.ToLower(img.ID) == key {
			if format == "text" {
				fmt.Printf("%s\n", img.ID)
				if img.Description != "" {
					fmt.Printf("  %s\n", img.Description)
				}
				if img.Filename != "" {
					fmt.Printf("  filename: %s\n", img.Filename)
				}
				if img.URL != "" {
					fmt.Printf("  url: %s\n", img.URL)
				}
				fmt.Printf("  download: fenpod image download %s\n", img.ID)
				return nil
			}
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			return enc.Encode(map[string]any{
				"ok": true, "implementation": "go", "image": img,
			})
		}
	}
	return fmt.Errorf("not in image manifest: %q (try: fenpod image list)", id)
}

func cmdImageList(args []string) error {
	format := "json"
	manifest := ""
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--format":
			if i+1 >= len(args) {
				return fmt.Errorf("--format requires json or text")
			}
			i++
			format = args[i]
		case a == "--format=json":
			format = "json"
		case a == "--format=text":
			format = "text"
		case a == "--manifest":
			if i+1 >= len(args) {
				return fmt.Errorf("--manifest requires a path")
			}
			i++
			manifest = args[i]
		default:
			return fmt.Errorf("unknown flag %s", a)
		}
	}
	listing, err := imagedl.ListManifestImages(manifest)
	if err != nil {
		return err
	}
	if format == "text" {
		for _, img := range listing.Images {
			rec := ""
			if img.RecommendedOnHost != nil && *img.RecommendedOnHost {
				rec = " *recommended*"
			}
			local := ""
			if len(img.LocalMatches) > 0 {
				local = " [local]"
			}
			fmt.Printf("%s\t%s%s%s\n", img.ID, img.Filename, rec, local)
		}
		return nil
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(listing)
}

func cmdImageResolve(args []string) error {
	format := "json"
	manifest := ""
	id := ""
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--format":
			if i+1 >= len(args) {
				return fmt.Errorf("--format requires json or text")
			}
			i++
			format = args[i]
		case a == "--format=json":
			format = "json"
		case a == "--format=text":
			format = "text"
		case a == "--manifest":
			if i+1 >= len(args) {
				return fmt.Errorf("--manifest requires a path")
			}
			i++
			manifest = args[i]
		case !strings.HasPrefix(a, "-"):
			id = a
		default:
			return fmt.Errorf("unknown flag %s", a)
		}
	}
	if id == "" {
		return fmt.Errorf("usage: fenpod image resolve <image-id>")
	}
	res, err := imagedl.ResolveImage(id, manifest)
	if err != nil {
		return err
	}
	if format == "text" {
		fmt.Printf("%s\nurl=%s\ndest=%s\nlocal=%s\n", res.Image.ID, res.URL, res.SuggestedDest, res.LocalPath)
		return nil
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(res)
}

func cmdImageResolveIndex(args []string) error {
	format := "text"
	verbose := false
	iso := ""
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--format":
			if i+1 >= len(args) {
				return fmt.Errorf("--format requires json or text")
			}
			i++
			format = args[i]
		case a == "--format=json":
			format = "json"
		case a == "--format=text":
			format = "text"
		case a == "--verbose" || a == "-v":
			verbose = true
		case !strings.HasPrefix(a, "-"):
			iso = a
		default:
			return fmt.Errorf("unknown flag %s\nusage: fenpod image resolve-index <path.iso> [--format json|text] [--verbose]", a)
		}
	}
	if iso == "" {
		return fmt.Errorf("usage: fenpod image resolve-index <path.iso> [--format json|text] [--verbose]")
	}
	res, err := unattend.ResolveImageIndex(iso)
	if err != nil {
		return err
	}
	if verbose && len(res.Editions) > 0 {
		fmt.Fprintf(os.Stderr, "resolve-index %s\n", res.ISO)
		for _, e := range res.Editions {
			fmt.Fprintf(os.Stderr, "  %d\t%s\n", e.Index, e.Name)
		}
		fmt.Fprintf(os.Stderr, "chosen=%d source=%s\n", res.Index, res.Source)
	}
	if format == "json" {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(res)
	}
	fmt.Println(res.Index)
	return nil
}

func cmdImagePruneRepacked(args []string) error {
	format := "json"
	dryRun := false
	var roots []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--dry-run":
			dryRun = true
		case a == "--root":
			if i+1 >= len(args) {
				return fmt.Errorf("--root requires a path")
			}
			i++
			roots = append(roots, args[i])
		case a == "--format":
			if i+1 >= len(args) {
				return fmt.Errorf("--format requires json or text")
			}
			i++
			format = args[i]
		case a == "--format=json":
			format = "json"
		case a == "--format=text":
			format = "text"
		default:
			return fmt.Errorf("unknown flag %s", a)
		}
	}
	removed, kept, err := imagedl.PruneSupersededRepacked(dryRun, roots...)
	if err != nil {
		return err
	}
	payload := map[string]any{
		"ok": true, "implementation": "go", "dry_run": dryRun, "kept": kept, "removed": removed,
	}
	if format == "text" {
		fmt.Printf("kept=%s removed=%d dry_run=%v\n", kept, len(removed), dryRun)
		for _, p := range removed {
			fmt.Println(p)
		}
		return nil
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(payload)
}

func cmdImageDownload(args []string) error {
	format := "json"
	url := ""
	dest := ""
	imageID := ""
	force := false
	skipVerify := false
	manifest := ""
	expectSHA := ""
	interactive, manual := false, false
	var headers map[string]string
	var plan *imagedl.DownloadPlan
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--force":
			force = true
		case a == "--skip-verify":
			skipVerify = true
		case a == "--interactive":
			interactive = true
		case a == "--manual":
			manual = true
		case a == "--format":
			if i+1 >= len(args) {
				return fmt.Errorf("--format requires json or text")
			}
			i++
			format = args[i]
		case a == "--format=json":
			format = "json"
		case a == "--format=text":
			format = "text"
		case a == "--url":
			if i+1 >= len(args) {
				return fmt.Errorf("--url requires a value")
			}
			i++
			url = args[i]
		case a == "--dest":
			if i+1 >= len(args) {
				return fmt.Errorf("--dest requires a path")
			}
			i++
			dest = args[i]
		case a == "--sha256":
			if i+1 >= len(args) {
				return fmt.Errorf("--sha256 requires a hex digest")
			}
			i++
			expectSHA = args[i]
		case a == "--manifest":
			if i+1 >= len(args) {
				return fmt.Errorf("--manifest requires a path")
			}
			i++
			manifest = args[i]
		case !strings.HasPrefix(a, "-"):
			imageID = a
		default:
			return fmt.Errorf("unknown flag %s\nusage: fenpod image download <id> [--interactive|--manual] | --url URL --dest PATH", a)
		}
	}
	if interactive && manual {
		return fmt.Errorf("--interactive and --manual are mutually exclusive")
	}
	if (interactive || manual) && url != "" {
		return fmt.Errorf("--interactive/--manual resolve a Microsoft link for <image-id>; with --url the link is already known")
	}
	if err := applyMicrosoftResolveFlags(interactive, manual); err != nil {
		return err
	}
	if imageID != "" && url == "" {
		p, err := imagedl.PrepareDownload(imageID, manifest)
		if err != nil {
			if imagedl.ResolveModeFromEnv() == imagedl.ResolveModeAuto &&
				imagedl.ShouldSuggestInteractive(err, imagedl.IsTerminal(os.Stdin), imagedl.IsTerminal(os.Stdout)) {
				fmt.Fprintf(os.Stderr, "%s\n\n", imagedl.InteractiveHint(imageID))
			}
			return err
		}
		plan = &p
		url = p.URL
		if dest == "" {
			dest = p.Dest
		}
		headers = p.Headers
		if expectSHA == "" {
			expectSHA = p.ExpectedSHA256
		}
		if p.LocalPath != "" && !force {
			if expectSHA != "" && !skipVerify {
				if err := imagedl.VerifySHA256(p.LocalPath, expectSHA); err != nil {
					return err
				}
			}
			payload := map[string]any{
				"ok": true, "skipped": true, "implementation": "go",
				"strategy": p.Strategy, "local_path": p.LocalPath,
				"message": p.Message, "sha256_ok": expectSHA != "",
			}
			if format == "text" {
				fmt.Printf("already local: %s\n", p.LocalPath)
				return nil
			}
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			return enc.Encode(payload)
		}
		if format == "text" && p.Message != "" {
			fmt.Println(p.Message)
		}
	}
	if url == "" || dest == "" {
		return fmt.Errorf("image download requires <image-id> or --url and --dest")
	}
	if headers == nil && (imagedl.IsDirectISODownloadURL(url) || strings.Contains(strings.ToLower(url), "microsoft.com")) {
		headers = imagedl.CDNHeaders("")
	}
	res, err := imagedl.DownloadResumable(url, dest, headers)
	if err != nil {
		return err
	}
	if expectSHA != "" && !skipVerify && !strings.HasSuffix(res.Path, ".part") {
		if err := imagedl.VerifySHA256(res.Path, expectSHA); err != nil {
			return err
		}
		res.Message += " sha256=ok"
	} else if expectSHA == "" && !skipVerify && plan != nil && plan.Strategy == "microsoft_picker" {
		// win11-client-x64 may have empty pinned sha256; the browser fallback can scrape it (imagedl.FetchPublishSHA256ViaBrowser).
		res.Message += " (sha256 not verified — pin sha256 in image-manifest or pass --sha256 / --skip-verify)"
	}
	payload := map[string]any{
		"ok": res.OK, "path": res.Path, "bytes_written": res.BytesWritten,
		"resumed": res.Resumed, "status_code": res.StatusCode,
		"implementation": "go", "message": res.Message,
	}
	if plan != nil {
		payload["strategy"] = plan.Strategy
		payload["release_label"] = plan.ReleaseLabel
		payload["build_major"] = plan.BuildMajor
		payload["filename"] = plan.Filename
	}
	if format == "text" {
		fmt.Println(res.Message)
		return nil
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(payload)
}

// applyMicrosoftResolveFlags maps --interactive / --manual onto the imagedl environment switches
// (FENPOD_MICROSOFT_DOWNLOAD_INTERACTIVE / _MANUAL), which every Microsoft ISO resolve honours.
func applyMicrosoftResolveFlags(interactive, manual bool) error {
	switch {
	case interactive:
		if err := os.Unsetenv(imagedl.ManualEnv); err != nil {
			return err
		}
		return os.Setenv(imagedl.InteractiveEnv, "1")
	case manual:
		return os.Setenv(imagedl.ManualEnv, "1")
	}
	return nil
}

func cmdUpdate(args []string) error {
	format := "json"
	opts := maintenance.UpdateOptions{}
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--write-local":
			opts.WriteLocal = true
		case a == "--catalog-only":
			opts.CatalogOnly = true
		case a == "--images-only":
			opts.ImagesOnly = true
		case a == "--format":
			if i+1 >= len(args) {
				return fmt.Errorf("--format requires json or text")
			}
			i++
			format = args[i]
		case a == "--format=json":
			format = "json"
		case a == "--format=text":
			format = "text"
		default:
			return fmt.Errorf("unknown flag %s", a)
		}
	}
	res := maintenance.UpdateManifests(opts)
	if format == "text" {
		fmt.Println(res.Message)
		for _, e := range res.Errors {
			fmt.Fprintln(os.Stderr, e)
		}
		if !res.OK {
			return fmt.Errorf("update failed")
		}
		return nil
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(res); err != nil {
		return err
	}
	if !res.OK {
		return fmt.Errorf("update failed")
	}
	return nil
}

func cmdUpgrade(args []string) error {
	format := "json"
	dryRun := false
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--dry-run":
			dryRun = true
		case a == "--format":
			if i+1 >= len(args) {
				return fmt.Errorf("--format requires json or text")
			}
			i++
			format = args[i]
		case a == "--format=json":
			format = "json"
		case a == "--format=text":
			format = "text"
		default:
			return fmt.Errorf("unknown flag %s", a)
		}
	}
	res := maintenance.UpgradeCLI(dryRun)
	if format == "text" {
		fmt.Println(res.Message)
		return nil
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(res)
}

func cmdMarkInstallComplete(args []string) error {
	format := "json"
	var vt vmTarget
	for i := 0; i < len(args); i++ {
		a := args[i]
		if ok, err := handleVMTargetFlag(a, args, &i, &vt); ok {
			if err != nil {
				return err
			}
			continue
		}
		switch {
		case a == "--format":
			if i+1 >= len(args) {
				return fmt.Errorf("--format requires json or text")
			}
			i++
			format = args[i]
		case a == "--format=json":
			format = "json"
		case a == "--format=text":
			format = "text"
		case !strings.HasPrefix(a, "-"):
			vt.name = a
		default:
			return fmt.Errorf("unknown flag %s", a)
		}
	}
	vmName := vt.resolve()
	path, err := qemu.MarkGuestInstalled(vmName)
	if err != nil {
		return err
	}
	msg := fmt.Sprintf("Marked %q install complete (%s)", vmName, path)
	if format == "text" {
		fmt.Println(msg)
		return nil
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(map[string]any{
		"ok": true, "implementation": "go", "vm_name": vmName, "marker": path, "message": msg,
	})
}

func cmdGuestProvisionCheck(args []string) error {
	format := "json"
	var vt vmTarget
	for i := 0; i < len(args); i++ {
		a := args[i]
		if ok, err := handleVMTargetFlag(a, args, &i, &vt); ok {
			if err != nil {
				return err
			}
			continue
		}
		switch {
		case a == "--format":
			if i+1 >= len(args) {
				return fmt.Errorf("--format requires json or text")
			}
			i++
			format = args[i]
		case a == "--format=json":
			format = "json"
		case a == "--format=text":
			format = "text"
		default:
			return fmt.Errorf("unknown flag %s", a)
		}
	}
	vmName := vt.resolve()
	vmDir, err := paths.QemuVMDir(vmName)
	if err != nil {
		return err
	}
	c, err := agent.ClientForVMDir(vmDir)
	if err != nil {
		return err
	}
	run := c.RunGuestProvisionCheckTask(120 * time.Second)
	payload := map[string]any{
		"ok": run.OK, "implementation": "go", "backend": "agent",
		"vm_name": vmName, "exit_code": run.ExitCode, "error": run.Error, "data": run.Data,
	}
	if format == "text" {
		if run.OK {
			fmt.Println("guest-provision-check ok")
			return nil
		}
		fmt.Fprintf(os.Stderr, "guest-provision-check failed: %s\n", run.Error)
		return fmt.Errorf("guest-provision-check failed")
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(payload); err != nil {
		return err
	}
	if !run.OK {
		return fmt.Errorf("guest-provision-check failed")
	}
	return nil
}

func cmdWatchSetup(args []string) error {
	format := "text"
	var vt vmTarget
	interval := 5.0
	maxIter := -1 // unlimited by default on text TTY path
	once := false
	for i := 0; i < len(args); i++ {
		a := args[i]
		if ok, err := handleVMTargetFlag(a, args, &i, &vt); ok {
			if err != nil {
				return err
			}
			continue
		}
		switch {
		case a == "--once":
			once = true
		case a == "--format":
			if i+1 >= len(args) {
				return fmt.Errorf("--format requires json or text")
			}
			i++
			format = args[i]
		case a == "--format=json":
			format = "json"
		case a == "--format=text":
			format = "text"
		case a == "--interval":
			if i+1 >= len(args) {
				return fmt.Errorf("--interval requires seconds")
			}
			i++
			v, err := strconv.ParseFloat(args[i], 64)
			if err != nil {
				return fmt.Errorf("--interval: %w", err)
			}
			interval = v
		case a == "--max-iterations":
			if i+1 >= len(args) {
				return fmt.Errorf("--max-iterations requires an integer")
			}
			i++
			n, err := strconv.Atoi(args[i])
			if err != nil {
				return fmt.Errorf("--max-iterations: %w", err)
			}
			maxIter = n
		default:
			return fmt.Errorf("unknown flag %s", a)
		}
	}
	vmName := vt.resolve()
	vmDir, err := watchsetup.ResolveVMDir(vmName)
	if err != nil {
		return err
	}
	if once || (format == "json" && maxIter < 0) {
		act := watchsetup.Snapshot(watchsetup.Options{VMDir: vmDir, ProbeGuest: true})
		if format == "json" {
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			return enc.Encode(map[string]any{
				"ok": true, "implementation": "go", "activity": act, "line": act.FormatLine(),
			})
		}
		fmt.Println(act.FormatLine())
		return nil
	}
	opts := watchsetup.Options{
		VMDir: vmDir, Interval: time.Duration(interval * float64(time.Second)),
		MaxIterations: maxIter, ProbeGuest: true,
	}
	res := watchsetup.Watch(opts)
	if format == "text" {
		for _, line := range res.Lines {
			fmt.Println(line)
		}
		fmt.Println(res.Message)
		return nil
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(res)
}

const guestAgentUsage = "usage: fenpod guest-agent upgrade [--vm-name NAME] | ui-bridge [--vm-name NAME] [--next /ui/PATH] [--no-open] [--ttl SECONDS]"

func cmdGuestAgent(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("%s", guestAgentUsage)
	}
	switch args[0] {
	case "upgrade":
		return cmdGuestAgentUpgrade(args[1:])
	case "ui-bridge":
		return cmdGuestAgentUIBridge(args[1:])
	default:
		return fmt.Errorf("%s", guestAgentUsage)
	}
}

// cmdGuestAgentUIBridge serves a loopback page that signs the browser in to the agent
// UI. URL and token come from FENPOD_AGENT_URL / FENPOD_AGENT_TOKEN (scripts/agent-curl.sh
// --print-env) so the token never appears in argv.
func cmdGuestAgentUIBridge(args []string) error {
	next, open, ttl := "/ui/", true, 8*time.Second
	var vt vmTarget
	for i := 0; i < len(args); i++ {
		if ok, err := handleVMTargetFlag(args[i], args, &i, &vt); ok {
			if err != nil {
				return err
			}
			continue
		}
		switch a := args[i]; {
		case a == "--next" && i+1 < len(args):
			i++
			next = args[i]
		case a == "--no-open":
			open = false
		case a == "--ttl" && i+1 < len(args):
			i++
			sec, err := strconv.Atoi(args[i])
			if err != nil || sec <= 0 {
				return fmt.Errorf("--ttl needs a positive number of seconds")
			}
			ttl = time.Duration(sec) * time.Second
		default:
			return fmt.Errorf("unknown flag %s\n%s", a, guestAgentUsage)
		}
	}
	base := strings.TrimSpace(os.Getenv("FENPOD_AGENT_URL"))
	token := strings.TrimSpace(os.Getenv("FENPOD_AGENT_TOKEN"))
	if base == "" || token == "" {
		// No override: use the VM's own agent forward and token.
		vmDir, err := paths.QemuVMDir(vt.resolve())
		if err != nil {
			return err
		}
		host, port := agent.AgentNATHostPort(vmDir)
		base = env.AgentBaseURL(host, port)
		token = agent.ResolveTokenForVM(vmDir)
		if token == "" {
			return fmt.Errorf("no guest agent token for %s (is the VM created? or set FENPOD_AGENT_URL and FENPOD_AGENT_TOKEN)", vmDir)
		}
	}
	url, done, err := agentui.Serve(agentui.Page(base, token, agentui.NormalizeNext(next)), ttl)
	if err != nil {
		return err
	}
	fmt.Printf("  bridge: %s\n", url)
	if open {
		if err := agentui.OpenBrowser(url); err != nil {
			fmt.Fprintf(os.Stderr, "warning: could not open a browser (%v); open %s yourself within %s\n", err, url, ttl)
		}
	}
	<-done
	return nil
}

func cmdGuestAgentUpgrade(args []string) error {
	format := "json"
	var vt vmTarget
	binary := ""
	waitSec := 180.0
	for i := 0; i < len(args); i++ {
		a := args[i]
		if ok, err := handleVMTargetFlag(a, args, &i, &vt); ok {
			if err != nil {
				return err
			}
			continue
		}
		switch {
		case a == "--format":
			if i+1 >= len(args) {
				return fmt.Errorf("--format requires json or text")
			}
			i++
			format = args[i]
		case a == "--format=json":
			format = "json"
		case a == "--format=text":
			format = "text"
		case a == "--binary":
			if i+1 >= len(args) {
				return fmt.Errorf("--binary requires a path")
			}
			i++
			binary = args[i]
		case a == "--wait-sec":
			if i+1 >= len(args) {
				return fmt.Errorf("--wait-sec requires a number")
			}
			i++
			v, err := strconv.ParseFloat(args[i], 64)
			if err != nil {
				return fmt.Errorf("--wait-sec: %w", err)
			}
			waitSec = v
		default:
			return fmt.Errorf("unknown flag %s", a)
		}
	}
	vmName := vt.resolve()
	vmDir, err := paths.QemuVMDir(vmName)
	if err != nil {
		return err
	}
	c, err := agent.ClientForVMDir(vmDir)
	if err != nil {
		return err
	}
	res := agentupgrade.Upgrade(agentupgrade.Options{
		Client: &c, HostBinary: binary, WaitTimeout: time.Duration(waitSec * float64(time.Second)),
	})
	if format == "text" {
		if res.OK {
			fmt.Println("guest-agent upgrade ok")
			return nil
		}
		return fmt.Errorf("guest-agent upgrade failed: %s", res.Detail)
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(res); err != nil {
		return err
	}
	if !res.OK {
		return fmt.Errorf("guest-agent upgrade failed")
	}
	return nil
}

func cmdEnableRDP(args []string) error {
	format := "json"
	var vt vmTarget
	for i := 0; i < len(args); i++ {
		a := args[i]
		if ok, err := handleVMTargetFlag(a, args, &i, &vt); ok {
			if err != nil {
				return err
			}
			continue
		}
		switch {
		case a == "--format":
			if i+1 >= len(args) {
				return fmt.Errorf("--format requires json or text")
			}
			i++
			format = args[i]
		case a == "--format=json":
			format = "json"
		case a == "--format=text":
			format = "text"
		default:
			return fmt.Errorf("unknown flag %s", a)
		}
	}
	vmName := vt.resolve()
	vmDir, err := paths.QemuVMDir(vmName)
	if err != nil {
		return err
	}
	c, err := agent.ClientForVMDir(vmDir)
	if err != nil {
		return err
	}
	run := c.RunEnableRDPTask("", 120*time.Second)
	payload := map[string]any{
		"ok": run.OK, "implementation": "go", "backend": "agent",
		"vm_name": vmName, "error": run.Error, "data": run.Data,
	}
	if format == "text" {
		if run.OK {
			fmt.Println("enable-rdp ok")
			return nil
		}
		return fmt.Errorf("enable-rdp failed: %s", run.Error)
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(payload); err != nil {
		return err
	}
	if !run.OK {
		return fmt.Errorf("enable-rdp failed")
	}
	return nil
}

func cmdImageListLocal(args []string) error {
	format := "json"
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--format":
			if i+1 >= len(args) {
				return fmt.Errorf("--format requires json or text")
			}
			i++
			format = args[i]
		case a == "--format=json":
			format = "json"
		case a == "--format=text":
			format = "text"
		default:
			return fmt.Errorf("unknown flag %s", a)
		}
	}
	res := imagedl.ListLocalISOs()
	if format == "text" {
		if len(res.ISOs) == 0 {
			fmt.Println("(no local ISOs found)")
			fmt.Println(res.Message)
			return nil
		}
		for _, iso := range res.ISOs {
			tag := ""
			if iso.Repacked {
				tag = "\trepacked"
			}
			fmt.Printf("%s\t%d%s\n", iso.Path, iso.Size, tag)
		}
		return nil
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(res)
}

func cmdDestroyVM(args []string) error {
	format := "json"
	confirm := false
	dryRun := false
	vmName := ""
	projectDir := ""
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--confirm" || a == "-y" || a == "--yes":
			confirm = true
		case a == "--dry-run":
			dryRun = true
		case a == "--format":
			if i+1 >= len(args) {
				return fmt.Errorf("--format requires json or text")
			}
			i++
			format = args[i]
		case a == "--format=json":
			format = "json"
		case a == "--format=text":
			format = "text"
		case a == "--vm-name":
			if i+1 >= len(args) {
				return fmt.Errorf("--vm-name requires a name")
			}
			i++
			vmName = args[i]
		case strings.HasPrefix(a, "--vm-name="):
			vmName = strings.TrimPrefix(a, "--vm-name=")
		case a == "--project" || a == "-C":
			if i+1 >= len(args) {
				return fmt.Errorf("--project requires a path")
			}
			i++
			projectDir = args[i]
		default:
			return fmt.Errorf("unknown flag %s\nusage: fenpod destroy-vm [--vm-name NAME|--project DIR] --confirm", a)
		}
	}
	vmName = project.ResolveVMName(vmName, projectDir)
	vmDir, _ := paths.QemuVMDir(vmName)
	if dryRun {
		payload := map[string]any{
			"ok": true, "dry_run": true, "implementation": "go",
			"vm_name": vmName, "vm_dir": vmDir, "would_require_confirm": !confirm,
		}
		if format == "text" {
			fmt.Printf("would destroy-vm name=%s dir=%s confirm=%v\n", vmName, vmDir, confirm)
			return nil
		}
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(payload)
	}
	res, err := qemu.DestroyVM(vmName, confirm)
	if err != nil {
		return err
	}
	payload := map[string]any{
		"ok": true, "implementation": "go", "vm_name": vmName,
		"vm_dir": res.VMDir, "stopped": res.Stopped, "removed": res.Removed,
		"message": res.Message,
	}
	if format == "text" {
		fmt.Println(res.Message)
		return nil
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(payload)
}

func cmdGuestService(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: fenpod guest-service list|status|start|stop|install|uninstall …")
	}
	switch args[0] {
	case "list":
		return cmdGuestServiceList(args[1:])
	case "status", "start", "stop":
		return cmdGuestServiceControl(args[0], args[1:])
	case "install":
		return cmdGuestServiceInstall(args[1:])
	case "uninstall":
		return cmdGuestServiceUninstall(args[1:])
	default:
		return fmt.Errorf("usage: fenpod guest-service list|status|start|stop|install|uninstall …")
	}
}

func guestServiceClient(vmName, projectDir string) (agent.Client, error) {
	vmName = project.ResolveVMName(vmName, projectDir)
	vmDir, err := paths.QemuVMDir(vmName)
	if err != nil {
		return agent.Client{}, err
	}
	return agent.ClientForVMDir(vmDir)
}

func cmdGuestServiceList(args []string) error {
	format := "json"
	var vt vmTarget
	for i := 0; i < len(args); i++ {
		a := args[i]
		if ok, err := handleVMTargetFlag(a, args, &i, &vt); ok {
			if err != nil {
				return err
			}
			continue
		}
		switch {
		case a == "--format":
			if i+1 >= len(args) {
				return fmt.Errorf("--format requires json or text")
			}
			i++
			format = args[i]
		case a == "--format=json":
			format = "json"
		case a == "--format=text":
			format = "text"
		default:
			return fmt.Errorf("unknown flag %s\nusage: fenpod guest-service list [--vm-name NAME|--project DIR] [--format json|text]", a)
		}
	}
	vmName := vt.resolve()
	projectDir := vt.projectDir
	c, err := guestServiceClient(vmName, projectDir)
	if err != nil {
		return err
	}
	run := c.RunServiceTask(agent.ServiceTaskOptions{Action: "list"})
	payload := map[string]any{
		"ok": run.OK, "implementation": "go", "backend": "agent",
		"vm_name": vmName, "exit_code": run.ExitCode, "error": run.Error, "data": run.Data,
	}
	if format == "text" {
		if !run.OK {
			return fmt.Errorf("guest-service list failed: %s", run.Error)
		}
		services, _ := run.Data["services"].([]any)
		for _, row := range services {
			m, ok := row.(map[string]any)
			if !ok {
				continue
			}
			fmt.Printf("%v\t%v\t%v\t%v\n", m["name"], m["display_name"], m["status"], m["start_type"])
		}
		return nil
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(payload); err != nil {
		return err
	}
	if !run.OK {
		return fmt.Errorf("guest-service list failed")
	}
	return nil
}

func cmdGuestServiceControl(action string, args []string) error {
	format := "json"
	var vt vmTarget
	name := ""
	resilient := false
	for i := 0; i < len(args); i++ {
		a := args[i]
		if ok, err := handleVMTargetFlag(a, args, &i, &vt); ok {
			if err != nil {
				return err
			}
			continue
		}
		switch {
		case a == "--resilient":
			resilient = true
		case a == "--format":
			if i+1 >= len(args) {
				return fmt.Errorf("--format requires json or text")
			}
			i++
			format = args[i]
		case a == "--format=json":
			format = "json"
		case a == "--format=text":
			format = "text"
		case a == "--name":
			if i+1 >= len(args) {
				return fmt.Errorf("--name requires a service name")
			}
			i++
			name = args[i]
		case !strings.HasPrefix(a, "-"):
			name = a
		default:
			return fmt.Errorf("unknown flag %s\nusage: fenpod guest-service %s <name> [--vm-name NAME]", action, action)
		}
	}
	if strings.TrimSpace(name) == "" {
		return fmt.Errorf("usage: fenpod guest-service %s <name> [--vm-name NAME|--project DIR]", action)
	}
	vmName := vt.resolve()
	projectDir := vt.projectDir
	c, err := guestServiceClient(vmName, projectDir)
	if err != nil {
		return err
	}
	run := c.RunServiceTask(agent.ServiceTaskOptions{Action: action, Name: name, Resilient: resilient})
	payload := map[string]any{
		"ok": run.OK, "implementation": "go", "backend": "agent", "action": action,
		"vm_name": vmName, "name": name, "exit_code": run.ExitCode, "error": run.Error, "data": run.Data,
	}
	if format == "text" {
		if !run.OK {
			return fmt.Errorf("guest-service %s failed: %s", action, run.Error)
		}
		fmt.Printf("%s %s ok\n", action, name)
		return nil
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(payload); err != nil {
		return err
	}
	if !run.OK {
		return fmt.Errorf("guest-service %s failed", action)
	}
	return nil
}

func cmdGuestServiceInstall(args []string) error {
	format := "json"
	var vt vmTarget
	exePath := ""
	workDir := ""
	var exeArgs []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if ok, err := handleVMTargetFlag(a, args, &i, &vt); ok {
			if err != nil {
				return err
			}
			continue
		}
		switch {
		case a == "--format":
			if i+1 >= len(args) {
				return fmt.Errorf("--format requires json or text")
			}
			i++
			format = args[i]
		case a == "--format=json":
			format = "json"
		case a == "--format=text":
			format = "text"
		case a == "--exe":
			if i+1 >= len(args) {
				return fmt.Errorf("--exe requires a guest path")
			}
			i++
			exePath = args[i]
		case a == "--workdir":
			if i+1 >= len(args) {
				return fmt.Errorf("--workdir requires a path")
			}
			i++
			workDir = args[i]
		case a == "--":
			exeArgs = append(exeArgs, args[i+1:]...)
			i = len(args)
		case !strings.HasPrefix(a, "-"):
			if exePath == "" {
				exePath = a
			} else {
				exeArgs = append(exeArgs, a)
			}
		default:
			return fmt.Errorf("unknown flag %s\nusage: fenpod guest-service install --exe <guest-path> [--vm-name NAME|--project DIR]", a)
		}
	}
	if strings.TrimSpace(exePath) == "" {
		return fmt.Errorf("usage: fenpod guest-service install --exe <guest-path>")
	}
	vmName := vt.resolve()
	projectDir := vt.projectDir
	c, err := guestServiceClient(vmName, projectDir)
	if err != nil {
		return err
	}
	run := c.RunServiceInstallTask(agent.ServiceInstallOptions{
		ExePath: exePath, ExeArgs: exeArgs, WorkingDirectory: workDir,
	})
	payload := map[string]any{
		"ok": run.OK, "implementation": "go", "backend": "agent", "action": "install",
		"vm_name": vmName, "exe_path": exePath, "exit_code": run.ExitCode, "error": run.Error, "data": run.Data,
	}
	if format == "text" {
		if !run.OK {
			return fmt.Errorf("guest-service install failed: %s", run.Error)
		}
		fmt.Println("guest-service install ok")
		return nil
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(payload); err != nil {
		return err
	}
	if !run.OK {
		return fmt.Errorf("guest-service install failed")
	}
	return nil
}

func cmdGuestServiceUninstall(args []string) error {
	format := "json"
	var vt vmTarget
	exePath := ""
	serviceName := ""
	removeSCM := false
	for i := 0; i < len(args); i++ {
		a := args[i]
		if ok, err := handleVMTargetFlag(a, args, &i, &vt); ok {
			if err != nil {
				return err
			}
			continue
		}
		switch {
		case a == "--remove-scm":
			removeSCM = true
		case a == "--format":
			if i+1 >= len(args) {
				return fmt.Errorf("--format requires json or text")
			}
			i++
			format = args[i]
		case a == "--format=json":
			format = "json"
		case a == "--format=text":
			format = "text"
		case a == "--exe":
			if i+1 >= len(args) {
				return fmt.Errorf("--exe requires a guest path")
			}
			i++
			exePath = args[i]
		case a == "--name":
			if i+1 >= len(args) {
				return fmt.Errorf("--name requires a service name")
			}
			i++
			serviceName = args[i]
		case !strings.HasPrefix(a, "-"):
			if serviceName == "" {
				serviceName = a
			}
		default:
			return fmt.Errorf("unknown flag %s\nusage: fenpod guest-service uninstall [--name NAME|--exe PATH] [--project DIR] [--remove-scm]", a)
		}
	}
	if exePath == "" && serviceName == "" {
		return fmt.Errorf("usage: fenpod guest-service uninstall --name NAME|--exe PATH")
	}
	vmName := vt.resolve()
	projectDir := vt.projectDir
	c, err := guestServiceClient(vmName, projectDir)
	if err != nil {
		return err
	}
	run := c.RunServiceUninstallTask(agent.ServiceUninstallOptions{
		ExePath: exePath, ServiceName: serviceName, RemoveSCM: removeSCM,
	})
	payload := map[string]any{
		"ok": run.OK, "implementation": "go", "backend": "agent", "action": "uninstall",
		"vm_name": vmName, "exit_code": run.ExitCode, "error": run.Error, "data": run.Data,
	}
	if format == "text" {
		if !run.OK {
			return fmt.Errorf("guest-service uninstall failed: %s", run.Error)
		}
		fmt.Println("guest-service uninstall ok")
		return nil
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(payload); err != nil {
		return err
	}
	if !run.OK {
		return fmt.Errorf("guest-service uninstall failed")
	}
	return nil
}

func cmdGuestInventory(args []string) error {
	format := "json"
	var vt vmTarget
	maxPrograms := 600
	opts := inventory.Options{}
	for i := 0; i < len(args); i++ {
		a := args[i]
		if ok, err := handleVMTargetFlag(a, args, &i, &vt); ok {
			if err != nil {
				return err
			}
			continue
		}
		switch {
		case a == "--no-winget":
			opts.NoWinget = true
		case a == "--no-choco":
			opts.NoChoco = true
		case a == "--no-features":
			opts.NoFeatures = true
		case a == "--include-appx":
			opts.IncludeAppx = true
		case a == "--format":
			if i+1 >= len(args) {
				return fmt.Errorf("--format requires json or text")
			}
			i++
			format = args[i]
		case a == "--format=json":
			format = "json"
		case a == "--format=text":
			format = "text"
		case a == "--max-programs":
			if i+1 >= len(args) {
				return fmt.Errorf("--max-programs requires an integer")
			}
			i++
			n, err := strconv.Atoi(args[i])
			if err != nil {
				return fmt.Errorf("--max-programs: %w", err)
			}
			maxPrograms = n
		default:
			return fmt.Errorf("unknown flag %s\nusage: fenpod guest-inventory [--vm-name NAME|--project DIR] [--format json|text]", a)
		}
	}
	vmName := vt.resolve()
	vmDir, err := paths.QemuVMDir(vmName)
	if err != nil {
		return err
	}
	opts.VMDir = vmDir
	opts.MaxPrograms = maxPrograms
	res := inventory.Collect(opts)
	if format == "text" {
		fmt.Println(inventory.FormatSummary(res))
		if !res.OK {
			return fmt.Errorf("%s", res.Error)
		}
		return nil
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(res); err != nil {
		return err
	}
	if !res.OK {
		return fmt.Errorf("guest-inventory failed")
	}
	return nil
}

func cmdGuestLogs(args []string) error {
	format := "text"
	list := false
	all := false
	logName := ""
	lines := 40
	var vt vmTarget
	for i := 0; i < len(args); i++ {
		a := args[i]
		if ok, err := handleVMTargetFlag(a, args, &i, &vt); ok {
			if err != nil {
				return err
			}
			continue
		}
		switch {
		case a == "--list":
			list = true
		case a == "--all":
			all = true
		case a == "--format":
			if i+1 >= len(args) {
				return fmt.Errorf("--format requires json or text")
			}
			i++
			format = args[i]
		case a == "--format=json":
			format = "json"
		case a == "--format=text":
			format = "text"
		case a == "--lines":
			if i+1 >= len(args) {
				return fmt.Errorf("--lines requires an integer")
			}
			i++
			n, err := strconv.Atoi(args[i])
			if err != nil {
				return fmt.Errorf("--lines: %w", err)
			}
			lines = n
		case a == "--log":
			if i+1 >= len(args) {
				return fmt.Errorf("--log requires a filename")
			}
			i++
			logName = args[i]
		default:
			return fmt.Errorf("unknown flag %s\nusage: fenpod guest-logs [--list|--all|--log NAME] [--lines N] [--vm-name NAME|--project DIR]", a)
		}
	}
	vmName := vt.resolve()
	vmDir, err := paths.QemuVMDir(vmName)
	if err != nil {
		return err
	}
	res := guestlogs.Fetch(guestlogs.Options{
		VMDir: vmDir, LogName: logName, Lines: lines, All: all, List: list,
	})
	if format == "json" {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(res); err != nil {
			return err
		}
		if !res.OK {
			return fmt.Errorf("guest-logs failed")
		}
		return nil
	}
	if res.Text != "" {
		fmt.Println(res.Text)
	}
	for _, e := range res.Errors {
		fmt.Fprintf(os.Stderr, "%s\n", e)
	}
	if !res.OK {
		return fmt.Errorf("guest-logs failed")
	}
	return nil
}

func cmdAutomate(args []string) error {
	dryRun := false
	fromScratch := false
	confirmDestroy := false
	skipCreate := false
	format := "json"
	projectDir := ""
	vmName := ""
	windowsISO := ""
	installISORepacked := false
	diskGB := 0
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--dry-run":
			dryRun = true
		case a == "--from-scratch":
			fromScratch = true
		case a == "--confirm":
			confirmDestroy = true
		case a == "--skip-create":
			skipCreate = true
		case a == "--install-iso-repacked":
			installISORepacked = true
		case a == "--format":
			if i+1 >= len(args) {
				return fmt.Errorf("--format requires json or text")
			}
			i++
			format = args[i]
		case a == "--format=json":
			format = "json"
		case a == "--format=text":
			format = "text"
		case a == "--project" || a == "-C":
			if i+1 >= len(args) {
				return fmt.Errorf("--project requires a path")
			}
			i++
			projectDir = args[i]
		case a == "--vm-name":
			if i+1 >= len(args) {
				return fmt.Errorf("--vm-name requires a name")
			}
			i++
			vmName = args[i]
		case strings.HasPrefix(a, "--vm-name="):
			vmName = strings.TrimPrefix(a, "--vm-name=")
		case a == "--windows-iso":
			if i+1 >= len(args) {
				return fmt.Errorf("--windows-iso requires a path")
			}
			i++
			windowsISO = args[i]
		case strings.HasPrefix(a, "--windows-iso="):
			windowsISO = strings.TrimPrefix(a, "--windows-iso=")
		case a == "--disk-gb":
			if i+1 >= len(args) {
				return fmt.Errorf("--disk-gb requires an integer")
			}
			i++
			n, err := strconv.Atoi(args[i])
			if err != nil {
				return fmt.Errorf("--disk-gb: %w", err)
			}
			diskGB = n
		default:
			return fmt.Errorf("unknown flag %s", a)
		}
	}
	harness := ""
	if root, err := paths.ResolveHarnessRoot(""); err == nil {
		harness = root
	}
	createSpec := qemu.CreateVmSpec{
		VMName:             vmName,
		WindowsISO:         windowsISO,
		InstallISORepacked: installISORepacked,
		DiskGB:             diskGB,
		RepoRoot:           harness,
	}
	var sizeProject *project.Project
	if projectDir != "" {
		if loaded, err := project.LoadForCLI(projectDir); err == nil {
			createSpec.NATRules = project.ResolveNATRules(loaded)
			sizeProject = &loaded
		}
	}
	if !skipCreate {
		size, why, err := projectup.ResolveVMSize(sizeProject)
		if err != nil {
			return err
		}
		createSpec.CPUs, createSpec.MemoryMB = size.CPUs, size.MemoryMB
		if !dryRun {
			fmt.Fprintf(os.Stderr, "VM size: %d processors, %d MB memory (%s)\n", size.CPUs, size.MemoryMB, why)
		}
	}
	res := automate.Run(automate.Options{
		DryRun:         dryRun,
		FromScratch:    fromScratch,
		ConfirmDestroy: confirmDestroy,
		SkipCreate:     skipCreate,
		ProjectDir:     projectDir,
		HarnessRoot:    harness,
		VMName:         vmName,
		CreateSpec:     createSpec,
	})
	if format == "text" {
		fmt.Println(tui.RenderSteps("automate "+res.Status+" vm="+res.VMName, res.Steps))
		for _, w := range res.Warnings {
			fmt.Fprintf(os.Stderr, "warning: %s\n", w)
		}
		if !res.OK {
			fmt.Fprintln(os.Stderr, tui.RenderFailure(observability.FailureReport{
				Headline:             res.Message,
				Errors:               res.Errors,
				HarnessRoot:          harness,
				IncludeGuestLogHints: true,
			}))
			return fmt.Errorf("%s", res.Status)
		}
		return nil
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(res); err != nil {
		return err
	}
	if !res.OK {
		return fmt.Errorf("%s", res.Status)
	}
	return nil
}

func cmdProjectUp(args []string) error {
	dryRun := false
	vmOnly := false
	applyGuest := false
	fromScratch := false
	confirmDestroy := false
	skipCreate := false
	format := "json"
	projectDir := "."
	vmName := ""
	planPath := ""
	windowsISO := ""
	noSavedInstall := false
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--dry-run":
			dryRun = true
		case a == "--vm-only":
			vmOnly = true
		case a == "--apply-guest":
			applyGuest = true
		case a == "--from-scratch":
			fromScratch = true
		case a == "--confirm":
			confirmDestroy = true
		case a == "--skip-create":
			skipCreate = true
		case a == "--no-saved-install":
			noSavedInstall = true
		case a == "--windows-iso":
			if i+1 >= len(args) {
				return fmt.Errorf("--windows-iso requires a path")
			}
			i++
			windowsISO = args[i]
		case strings.HasPrefix(a, "--windows-iso="):
			windowsISO = strings.TrimPrefix(a, "--windows-iso=")
		case a == "--format":
			if i+1 >= len(args) {
				return fmt.Errorf("--format requires json or text")
			}
			i++
			format = args[i]
		case a == "--format=json":
			format = "json"
		case a == "--format=text":
			format = "text"
		case a == "--project" || a == "-C":
			if i+1 >= len(args) {
				return fmt.Errorf("--project requires a path")
			}
			i++
			projectDir = args[i]
		case a == "--vm-name":
			if i+1 >= len(args) {
				return fmt.Errorf("--vm-name requires a name")
			}
			i++
			vmName = args[i]
		case a == "--plan":
			if i+1 >= len(args) {
				return fmt.Errorf("--plan requires a path")
			}
			i++
			planPath = args[i]
		case !strings.HasPrefix(a, "-"):
			projectDir = a
		default:
			return fmt.Errorf("unknown flag %s", a)
		}
	}
	harness := ""
	if root, err := paths.ResolveHarnessRoot(""); err == nil {
		harness = root
	}
	res := projectup.Run(projectup.Options{
		DryRun:         dryRun,
		VMOnly:         vmOnly,
		ApplyGuest:     applyGuest,
		FromScratch:    fromScratch,
		ConfirmDestroy: confirmDestroy,
		SkipCreate:     skipCreate,
		ProjectDir:     projectDir,
		HarnessRoot:    harness,
		VMName:         vmName,
		PlanPath:       planPath,
		WindowsISO:     windowsISO,
		NoSavedInstall: noSavedInstall,
	})
	if format == "text" {
		fmt.Println(tui.RenderSteps(projectup.FormatText(res), res.Automate.Steps))
		if !res.OK {
			fmt.Fprintln(os.Stderr, tui.RenderFailure(observability.FailureReport{
				Headline:             res.Message,
				Errors:               res.Automate.Errors,
				HarnessRoot:          harness,
				IncludeGuestLogHints: true,
			}))
			return fmt.Errorf("%s", res.Status)
		}
		return nil
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(res); err != nil {
		return err
	}
	if !res.OK {
		return fmt.Errorf("%s", res.Status)
	}
	return nil
}

// cmdImagePickISO prints the best Windows ISO in iso-drop for the host architecture
// (arch-tagged filenames first, then newest).
func cmdImagePickISO(args []string) error {
	dir, arch := "", runtime.GOARCH
	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case a == "--iso-drop" && i+1 < len(args):
			i++
			dir = args[i]
		case a == "--arch" && i+1 < len(args):
			i++
			arch = args[i]
		default:
			return fmt.Errorf("unknown flag %s\nusage: fenpod image pick-iso [--iso-drop DIR] [--arch amd64|arm64]", a)
		}
	}
	if dir == "" {
		hr, err := paths.ResolveHarnessRoot("")
		if err != nil {
			return err
		}
		dir = filepath.Join(hr, paths.WindowsVMRelpath(), "iso-drop")
	}
	p, err := imagedl.PickISODropISO(dir, arch)
	if err != nil {
		return err
	}
	fmt.Println(p)
	return nil
}
