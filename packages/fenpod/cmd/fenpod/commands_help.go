package main

import (
	"fmt"
	"io"
	"strings"
)

// cmdDoc describes one top-level command for `fenpod help`, `fenpod help <cmd>`
// and `fenpod <cmd> --help`. Usage forms mirror the flags parsed in each cmd* function.
type cmdDoc struct {
	Name    string
	Group   string
	Usage   string // without the leading "fenpod "
	Summary string
	Pro     bool // Pro-only (Pro overlay verb or Community-side gate)
	Changes bool // creates/changes VMs, the guest or the host
	Alias   string
}

var helpGroups = []string{
	"Getting started",
	"Projects & state",
	"Catalog",
	"VM lifecycle",
	"Guest",
	"Images & ISO",
	"Host",
	"Diagnostics",
	"Licence & Pro",
	"Tooling",
}

var commandDocs = []cmdDoc{
	// Getting started
	{Name: "help", Group: "Getting started", Usage: "help [command]", Summary: "Show grouped commands, or one command's usage."},
	{Name: "version", Group: "Getting started", Usage: "version [--format json|text]", Summary: "Print the Fenpod version and edition."},
	{Name: "quickstart", Group: "Getting started", Usage: "quickstart [DIR] [--template ID] [--goal G] [--new-project] [--name N] [--id ID] [--run-up] [--skip-vm] [--skip-host-tools] [--from-scratch] [--no-interactive] [-y] [--force] [--format json|text]", Summary: "Guided first run: pick a template and write the project + state; then run: fenpod project up --from-scratch", Changes: true},
	{Name: "manual", Group: "Getting started", Usage: "manual [--format json|text]", Summary: "Print the built-in manual (workflows and commands)."},
	{Name: "doctor", Group: "Getting started", Usage: "doctor [--vm-name NAME] [--project DIR] [--skip-qemu-check] [--from-scratch] [--format json|text]", Summary: "Check host readiness (QEMU, KVM, tools, edition policy) for running a Windows VM."},
	{Name: "paths", Group: "Getting started", Usage: "paths [--format json|text]", Summary: "Show the directories Fenpod uses (cache, VMs, ISOs, config)."},

	// Projects & state
	{Name: "project", Group: "Projects & state", Usage: "project validate|init|verify|up|state <workspace> …", Summary: "Manage a project workspace (fenpod.toml): validate, init, verify, bring up, edit state.", Changes: true},
	{Name: "project-up", Group: "Projects & state", Usage: "project-up [--project DIR] [--vm-name NAME] [--windows-iso ISO] [--plan] [--dry-run] [--vm-only] [--skip-create] [--apply-guest] [--from-scratch] [--no-saved-install] [--confirm] [--format json|text]", Summary: "One command from project to ready VM: create/install Windows, then apply the guest state.", Changes: true},
	{Name: "state", Group: "Projects & state", Usage: "state init|show|add|remove|validate|plan|apply …", Summary: "Edit and apply the desired guest state (apps, bundles, image) of a project.", Changes: true},
	{Name: "validate-state", Group: "Projects & state", Usage: "validate-state <file> [--format json]", Summary: "Validate a state file (same as: state validate)."},
	{Name: "plan-state", Group: "Projects & state", Usage: "plan-state <file> [--format json]", Summary: "Show what applying a state file would do (same as: state plan)."},
	{Name: "apply", Group: "Projects & state", Alias: "apply-state", Usage: "apply [--project DIR | --state FILE | --from-state FILE] [--vm-name NAME] [--vm-dir DIR] [--plan FILE] [--dry-run] [--resume] [--guest] [--skip-iso-download] [--skip-health-gate] [--from-scratch] [--format json|text]", Summary: "Apply the desired state to the guest (install packages, run steps).", Changes: true},
	{Name: "apply-state", Group: "Projects & state", Usage: "apply-state … (alias of apply)", Summary: "Alias of apply.", Changes: true},

	// Catalog
	{Name: "catalog", Group: "Catalog", Usage: "catalog validate|validate-url-manifest|list|fetch|update|search|show|resolve|download|source|sign|refresh-publish …", Summary: "Browse, resolve, download and manage software catalogs and catalog sources."},
	{Name: "search", Group: "Catalog", Usage: "search <query> [--catalog-only|--images-only] [--limit N] [--format json|text]", Summary: "Search catalog packages and Windows images."},
	{Name: "catalog-plan", Group: "Catalog", Usage: "catalog-plan validate <plan.json>", Summary: "Validate a catalog install plan file."},
	{Name: "trust", Group: "Catalog", Usage: "trust verify <catalog.json> [--sidecar file.sig] [--require-signature] | trust key list|add|remove …", Summary: "Verify catalog signatures and manage trusted signing keys."},
	{Name: "update", Group: "Catalog", Usage: "update [--catalog-only|--images-only] [--write-local] [--format json|text]", Summary: "Refresh the catalog and image manifests."},

	// VM lifecycle
	{Name: "create-vm", Group: "VM lifecycle", Usage: "create-vm [--vm-name NAME] [--project DIR] [--windows-iso ISO] [--image-index N] [--cpus N] [--memory-mb MB] [--disk-gb GB] [--unattend XML | --attended] [--vm-user U] [--vm-password P] [--vm-hostname H] [--virtio-iso ISO] [--with-post-install] [--dry-run] [--format json|text]", Summary: "Create a QEMU Windows VM and start an unattended (or attended) install.", Changes: true},
	{Name: "automate", Group: "VM lifecycle", Usage: "automate [--project DIR] [--vm-name NAME] [--windows-iso ISO] [--install-iso-repacked ISO] [--disk-gb GB] [--skip-create] [--dry-run] [--from-scratch] [--confirm] [--format json|text]", Summary: "End-to-end: create the VM, wait for Windows setup, install the guest agent.", Changes: true},
	{Name: "resume", Group: "VM lifecycle", Usage: "resume [--vm-name NAME] [--project DIR] [--apply] [--no-interactive] [--format json|text]", Summary: "Detect where an interrupted build stopped and suggest (or run with --apply) the next step.", Changes: true},
	{Name: "start-vm", Group: "VM lifecycle", Usage: "start-vm [--vm-name NAME] [--project DIR] [--format json|text]", Summary: "Start an existing VM.", Changes: true},
	{Name: "stop-vm", Group: "VM lifecycle", Usage: "stop-vm [--vm-name NAME] [--project DIR] [--timeout SEC] [--force] [--format json|text]", Summary: "Shut Windows down cleanly, then stop the VM (--force: cut the power at once).", Changes: true},
	{Name: "destroy-vm", Group: "VM lifecycle", Usage: "destroy-vm [--vm-name NAME] [--project DIR] [--dry-run] [--confirm|-y] [--format json|text]", Summary: "Delete a VM and its disk (irreversible; asks for confirmation).", Changes: true},
	{Name: "list-vms", Group: "VM lifecycle", Usage: "list-vms [--format json|text]", Summary: "List Fenpod VMs on this host."},
	{Name: "vm-status", Group: "VM lifecycle", Usage: "vm-status [--vm-name NAME] [--project DIR] [--no-probe] [--format json|text]", Summary: "Show a VM's state (process, ports, guest agent reachability)."},
	{Name: "build-provisioning-iso", Group: "VM lifecycle", Usage: "build-provisioning-iso --vm-dir DIR [-o|--output ISO] [--token-vm-dir DIR] [--format json|text]", Summary: "Build the provisioning ISO (guest agent + first-boot scripts) for a VM.", Changes: true},
	{Name: "unattend", Group: "VM lifecycle", Usage: "unattend render [-o PATH] [--template PATH] [--vm-user U] [--vm-password P]", Summary: "Render the Autounattend.xml used for unattended Windows setup."},
	{Name: "mark-install-complete", Group: "VM lifecycle", Usage: "mark-install-complete [--vm-name NAME|--project DIR] [--format json|text]", Summary: "Record that Windows setup finished in a VM (for manual/attended installs).", Changes: true},

	// Guest
	{Name: "guest-agent", Group: "Guest", Usage: "guest-agent upgrade [--vm-name NAME] | ui-bridge [--vm-name NAME] [--next /ui/PATH] [--no-open] [--ttl SECONDS]", Summary: "Upgrade the in-guest Fenpod agent, or open its web UI (dashboard, jobs, catalog, logs) signed in.", Changes: true},
	{Name: "guest-tools", Group: "Guest", Usage: "guest-tools [--vm-name NAME|--project DIR] [--no-probe] [--provision-check] [--format json|text]", Summary: "Show the Fenpod guest tools (agent, tray) status in a VM."},
	{Name: "check-guest", Group: "Guest", Usage: "check-guest [--vm-name NAME] [--project DIR] [--format json|text]", Summary: "Check that the guest agent answers and the guest is healthy."},
	{Name: "guest-probe", Group: "Guest", Usage: "guest-probe [--vm-name NAME|--project DIR] [--format json|text]", Summary: "Probe the guest (OS, tools, agent) through the agent."},
	{Name: "guest-install-state", Group: "Guest", Usage: "guest-install-state [--vm-name NAME|--project DIR] [--component C]… [--format json|text]", Summary: "Report which components are installed in the guest."},
	{Name: "guest-provision-check", Group: "Guest", Usage: "guest-provision-check [--vm-name NAME|--project DIR] [--format json|text]", Summary: "Check first-boot provisioning results in the guest."},
	{Name: "guest-inventory", Group: "Guest", Usage: "guest-inventory [--vm-name NAME|--project DIR] [--max-programs N] [--include-appx] [--no-winget] [--no-choco] [--no-features] [--format json|text]", Summary: "List installed programs, winget/choco packages and Windows features in the guest."},
	{Name: "guest-logs", Group: "Guest", Usage: "guest-logs [--vm-name NAME|--project DIR] [--list] [--log NAME] [--all] [--lines N] [--format json|text]", Summary: "Read provisioning/agent logs from the guest."},
	{Name: "guest-service", Group: "Guest", Usage: "guest-service list|status|start|stop|install|uninstall … [--vm-name NAME|--project DIR]", Summary: "Manage Windows services in the guest.", Changes: true},
	{Name: "guest-recipe", Group: "Guest", Usage: "guest-recipe <dotnet|rust> [--vm-name NAME|--project DIR] [--format json|text]", Summary: "Run a built-in toolchain install recipe in the guest.", Changes: true},
	{Name: "enable-rdp", Group: "Guest", Usage: "enable-rdp [--vm-name NAME|--project DIR] [--format json|text]", Summary: "Enable Remote Desktop in the guest.", Changes: true},
	{Name: "watch-setup", Group: "Guest", Usage: "watch-setup [--vm-name NAME|--project DIR] [--interval SEC] [--max-iterations N] [--once] [--format json|text]", Summary: "Follow Windows setup / provisioning progress live."},
	{Name: "vm-screenshot", Group: "Guest", Usage: "vm-screenshot [--vm-name NAME|--project DIR] [--label L] [--keep-ppm] [--format json|text]", Summary: "Capture the VM screen to PNG."},
	{Name: "vm-input", Group: "Guest", Usage: "vm-input key <combo>|type <text>|move <x> <y>|click <x> <y>", Summary: "Send keyboard/mouse input to the VM console.", Pro: true, Changes: true},

	// Images & ISO
	{Name: "image", Group: "Images & ISO", Usage: "image list|list-local|local|show|recommend|guide|repack|resolve|resolve-index|search|download|download-recommended|verify|check-update|releases|fetch-manifest|install-browser|prune-repacked|pick-iso|research-releases|analyze-iso-drop …", Summary: "Find, download, verify and repack Windows ISOs (install-browser is Pro)."},

	// Host
	{Name: "setup-host", Group: "Host", Usage: "setup-host [--dry-run] [--install] [--strict] [--skip-qemu-check] [--format json|text]", Summary: "Check (and with --install, install) host prerequisites such as QEMU.", Changes: true},
	{Name: "host", Group: "Host", Usage: "host legal show|accept|list | host status | host install …", Summary: "Host status, third-party licence acceptance, and host tool installation.", Changes: true},
	{Name: "upgrade", Group: "Host", Usage: "upgrade [--dry-run] [--format json|text]", Summary: "Upgrade the Fenpod CLI itself.", Changes: true},
	{Name: "cache", Group: "Host", Usage: "cache status|mirror|mirror-url-catalog|mirror-toolchain|mirror-vs-layout|mirror-nuget|mirror-npm …", Summary: "Host-side network mirror for installers, toolchains, NuGet and npm.", Pro: true, Changes: true},
	{Name: "saved-installs", Group: "Host", Usage: "saved-installs list [--format json|text] | remove KEY | clear", Summary: "Installs kept so a rebuild skips Windows Setup and the software install: list or remove them.", Pro: true, Changes: true},
	{Name: "remote", Group: "Host", Usage: "remote init|package|list|status|doctor|revoke|complete-claim …", Summary: "Enrol and manage remote (managed) Windows hosts.", Pro: true, Changes: true},

	// Diagnostics
	{Name: "guest-boot-diag", Group: "Diagnostics", Usage: "guest-boot-diag [--vm-name NAME|--project DIR]", Summary: "Diagnose a guest that does not boot or reach the agent (serial log, QEMU state)."},
	{Name: "diagnose", Group: "Diagnostics", Usage: "diagnose …", Summary: "Install diagnostics: explain why Windows setup or provisioning is stuck.", Pro: true},
	{Name: "install-phase", Group: "Diagnostics", Usage: "install-phase classify|capture-reference|suggest|record --png FILE …", Summary: "Classify Windows setup screenshots into install phases.", Pro: true},
	{Name: "agent-gate-checklist", Group: "Diagnostics", Usage: "agent-gate-checklist [--vm-name NAME] [--project DIR] [--from-scratch]", Summary: "Run the agent gate checklist (G1-G15) and write evidence JSON; exits 1 on failure."},

	// Licence & Pro
	{Name: "license", Group: "Licence & Pro", Usage: "license status|activate <file>", Summary: "Show licence status or activate a licence file."},
	{Name: "sumex-staging", Group: "Licence & Pro", Usage: "sumex-staging write --staging DIR [--url-tsv FILE] | verify --staging DIR [--validators FILE]", Summary: "Integrity record for downloaded Sumex validator installers.", Pro: true},
	{Name: "tardoc-validate", Group: "Licence & Pro", Usage: "tardoc-validate [--base-url URL] [--offline-only] [--integration-only] [--repo-root DIR] [--format text|json]", Summary: "Run TARDOC validation checks.", Pro: true},

	// Tooling
	{Name: "json", Group: "Tooling", Usage: "json get PATH [--default VALUE] | json exists PATH  (reads JSON on stdin)", Summary: "Read a field from JSON on stdin, for shell scripts (exists: exit 1 when missing/false)."},
	{Name: "validate-powershell", Group: "Tooling", Usage: "validate-powershell [--all|--changed|--staged] [--repo-root DIR]", Summary: "Parse-check PowerShell scripts in the repository."},
}

func lookupCommandDoc(name string) (cmdDoc, bool) {
	for _, d := range commandDocs {
		if d.Name == name {
			return d, true
		}
	}
	return cmdDoc{}, false
}

func isHelpFlag(s string) bool { return s == "--help" || s == "-h" }

func printCommandHelp(w io.Writer, d cmdDoc) {
	fmt.Fprintf(w, "usage: fenpod %s\n\n  %s\n", d.Usage, d.Summary)
	var tags []string
	if d.Pro {
		tags = append(tags, "Fenpod Pro ("+ProInfoURL+")")
	} else {
		tags = append(tags, "Community")
	}
	if d.Changes {
		tags = append(tags, "changes VMs/guest/host")
	}
	fmt.Fprintf(w, "  Edition: %s\n", strings.Join(tags, "; "))
}

func printGroupedHelp(w io.Writer) {
	fmt.Fprintln(w, "fenpod — Windows dev VMs on QEMU, from project file to ready guest.")
	fmt.Fprintln(w, "usage: fenpod <command> [flags]     details: fenpod help <command> | fenpod <command> --help")
	for _, g := range helpGroups {
		fmt.Fprintf(w, "\n%s:\n", g)
		for _, d := range commandDocs {
			if d.Group != g || d.Name == "apply-state" {
				continue
			}
			name := d.Name
			if d.Pro {
				name += " (Pro)"
			}
			fmt.Fprintf(w, "  %-28s %s\n", name, d.Summary)
		}
	}
	fmt.Fprintln(w, "\n(Pro) = Fenpod Pro feature — "+ProInfoURL)
}
