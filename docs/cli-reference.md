---
title: CLI reference
description: Every fenpod command, grouped by purpose, with usage, main flags, an example and the edition (Community or Pro).
outline: deep
editLink: https://github.com/fenpod/fenpod/edit/main/docs/cli-reference.md
---

# CLI reference

The same information is built into the CLI: `fenpod help` lists every command by group, and `fenpod help <command>` or `fenpod <command> --help` prints one command's usage.

- **Edition**: *Community* commands are free and open source. *Pro* commands need a Fenpod Pro build ([details](https://fenpod.com/pricing)); a Pro build may add more `fenpod license` sub-commands.
- ⚠️ **Changes VMs/host** marks commands that create, change or delete VMs, change the guest, or change the host. Most of them accept `--dry-run` or `--plan`; try that first.
- Most guest commands pick the VM with `--vm-name NAME` or from a project with `--project DIR` (also `$VM_NAME`). Most commands accept `--format json` for scripting.

## Getting started

### `help`

Show grouped commands, or one command's usage.

- Edition: Community · read-only

```sh
fenpod help [command]
```

Example:

```sh
fenpod help create-vm
```

### `version`

Print the Fenpod version and edition.

- Edition: Community · read-only

```sh
fenpod version [--format json|text]
```

Example:

```sh
fenpod version --format json
```

### `quickstart`

Guided first run: pick a template and write the project + state; then run: fenpod project up --from-scratch

- Edition: Community · ⚠️ changes VMs/host

```sh
fenpod quickstart [DIR] [--template ID] [--goal G] [--new-project] [--name N] [--id ID] [--run-up] [--skip-vm] [--skip-host-tools] [--from-scratch] [--no-interactive] [-y] [--force] [--format json|text]
```

Example:

```sh
fenpod quickstart
```

### `manual`

Print the built-in manual (workflows and commands).

- Edition: Community · read-only

```sh
fenpod manual [--format json|text]
```

Example:

```sh
fenpod manual
```

### `doctor`

Check host readiness (QEMU, KVM, tools, edition policy) for running a Windows VM.

- Edition: Community · read-only

```sh
fenpod doctor [--vm-name NAME] [--project DIR] [--skip-qemu-check] [--from-scratch] [--format json|text]
```

Example:

```sh
fenpod doctor
```

### `paths`

Show the directories Fenpod uses (cache, VMs, ISOs, config).

- Edition: Community · read-only

```sh
fenpod paths [--format json|text]
```

Example:

```sh
fenpod paths
```

## Projects & state

### `project`

Manage a project workspace (fenpod.toml): validate, init, verify, bring up, edit state.

- Edition: Community · ⚠️ changes VMs/host

```sh
fenpod project validate|init|verify|up|state <workspace> …
```

Example:

```sh
fenpod project validate ./my-project
```

### `project-up`

One command from project to ready VM: create/install Windows, then apply the guest state.

- Edition: Community · ⚠️ changes VMs/host

```sh
fenpod project-up [--project DIR] [--vm-name NAME] [--windows-iso ISO] [--plan] [--dry-run] [--vm-only] [--skip-create] [--apply-guest] [--from-scratch] [--no-saved-install] [--confirm] [--format json|text]
```

Example:

```sh
fenpod project-up --project ./my-project --plan
```

### `state`

Edit and apply the desired guest state (apps, bundles, image) of a project.

- Edition: Community · ⚠️ changes VMs/host

```sh
fenpod state init|show|add|remove|validate|plan|apply …
```

Example:

```sh
fenpod state add git:latest
```

### `validate-state`

Validate a state file (same as: state validate).

- Edition: Community · read-only

```sh
fenpod validate-state <file> [--format json]
```

Example:

```sh
fenpod validate-state fenpod.state.json
```

### `plan-state`

Show what applying a state file would do (same as: state plan).

- Edition: Community · read-only

```sh
fenpod plan-state <file> [--format json]
```

Example:

```sh
fenpod plan-state fenpod.state.json
```

### `apply`

Apply the desired state to the guest (install packages, run steps).

- Edition: Community · ⚠️ changes VMs/host

```sh
fenpod apply [--project DIR | --state FILE | --from-state FILE] [--vm-name NAME] [--vm-dir DIR] [--plan FILE] [--dry-run] [--resume] [--guest] [--skip-iso-download] [--skip-health-gate] [--from-scratch] [--format json|text]
```

Example:

```sh
fenpod apply --project ./my-project --dry-run
```

### `apply-state`

Alias of apply.

- Edition: Community · ⚠️ changes VMs/host

```sh
fenpod apply-state … (alias of apply)
```

Example:

```sh
fenpod apply-state --project ./my-project
```

## Catalog

### `catalog`

Browse, resolve, download and manage software catalogs and catalog sources.

- Edition: Community · read-only

```sh
fenpod catalog validate|validate-url-manifest|list|fetch|update|search|show|resolve|download|source|sign|refresh-publish …
```

Example:

```sh
fenpod catalog show git
```

### `search`

Search catalog packages and Windows images.

- Edition: Community · read-only

```sh
fenpod search <query> [--catalog-only|--images-only] [--limit N] [--format json|text]
```

Example:

```sh
fenpod search vscode
```

### `catalog-plan`

Validate a catalog install plan file.

- Edition: Community · read-only

```sh
fenpod catalog-plan validate <plan.json>
```

Example:

```sh
fenpod catalog-plan validate plan.json
```

### `trust`

Verify catalog signatures and manage trusted signing keys.

- Edition: Community · read-only

```sh
fenpod trust verify <catalog.json> [--sidecar file.sig] [--require-signature] | trust key list|add|remove …
```

Example:

```sh
fenpod trust key list
```

### `update`

Refresh the catalog and image manifests.

- Edition: Community · read-only

```sh
fenpod update [--catalog-only|--images-only] [--write-local] [--format json|text]
```

Example:

```sh
fenpod update
```

## VM lifecycle

### `create-vm`

Create a QEMU Windows VM and start an unattended (or attended) install.

- Edition: Community · ⚠️ changes VMs/host

```sh
fenpod create-vm [--vm-name NAME] [--project DIR] [--windows-iso ISO] [--image-index N] [--cpus N] [--memory-mb MB] [--disk-gb GB] [--unattend XML | --attended] [--vm-user U] [--vm-password P] [--vm-hostname H] [--virtio-iso ISO] [--with-post-install] [--dry-run] [--format json|text]
```

Example:

```sh
fenpod create-vm --vm-name dev1 --dry-run
```

### `automate`

End-to-end: create the VM, wait for Windows setup, install the guest agent.

- Edition: Community · ⚠️ changes VMs/host

```sh
fenpod automate [--project DIR] [--vm-name NAME] [--windows-iso ISO] [--install-iso-repacked ISO] [--disk-gb GB] [--skip-create] [--dry-run] [--from-scratch] [--confirm] [--format json|text]
```

Example:

```sh
fenpod automate --project ./my-project --dry-run
```

### `resume`

Detect where an interrupted build stopped and suggest (or run with --apply) the next step.

- Edition: Community · ⚠️ changes VMs/host

```sh
fenpod resume [--vm-name NAME] [--project DIR] [--apply] [--no-interactive] [--format json|text]
```

Example:

```sh
fenpod resume --vm-name dev1
```

### `start-vm`

Start an existing VM.

- Edition: Community · ⚠️ changes VMs/host

```sh
fenpod start-vm [--vm-name NAME] [--project DIR] [--format json|text]
```

Example:

```sh
fenpod start-vm --vm-name dev1
```

### `stop-vm`

Shut Windows down cleanly, then stop the VM (--force: cut the power at once).

Windows is asked to shut down through the guest agent, or with the ACPI power
button when the agent cannot be reached. If it is still running after
`--timeout` seconds (default 600), the VM is powered off and the command says so.

- Edition: Community · ⚠️ changes VMs/host

```sh
fenpod stop-vm [--vm-name NAME] [--project DIR] [--timeout SEC] [--force] [--format json|text]
```

Example:

```sh
fenpod stop-vm --vm-name dev1
```

### `destroy-vm`

Delete a VM and its disk (irreversible; asks for confirmation).

- Edition: Community · ⚠️ changes VMs/host

```sh
fenpod destroy-vm [--vm-name NAME] [--project DIR] [--dry-run] [--confirm|-y] [--format json|text]
```

Example:

```sh
fenpod destroy-vm --vm-name dev1 --dry-run
```

### `list-vms`

List Fenpod VMs on this host.

- Edition: Community · read-only

```sh
fenpod list-vms [--format json|text]
```

Example:

```sh
fenpod list-vms
```

### `vm-status`

Show a VM's state (process, ports, guest agent reachability).

- Edition: Community · read-only

```sh
fenpod vm-status [--vm-name NAME] [--project DIR] [--no-probe] [--format json|text]
```

Example:

```sh
fenpod vm-status --vm-name dev1
```

### `build-provisioning-iso`

Build the provisioning ISO (guest agent + first-boot scripts) for a VM.

- Edition: Community · ⚠️ changes VMs/host

```sh
fenpod build-provisioning-iso --vm-dir DIR [-o|--output ISO] [--token-vm-dir DIR] [--format json|text]
```

Example:

```sh
fenpod build-provisioning-iso --vm-dir ~/.fenpod/vms/dev1
```

### `unattend`

Render the Autounattend.xml used for unattended Windows setup.

- Edition: Community · read-only

```sh
fenpod unattend render [-o PATH] [--template PATH] [--vm-user U] [--vm-password P]
```

Example:

```sh
fenpod unattend render -o Autounattend.xml
```

### `mark-install-complete`

Record that Windows setup finished in a VM (for manual/attended installs).

- Edition: Community · ⚠️ changes VMs/host

```sh
fenpod mark-install-complete [--vm-name NAME|--project DIR] [--format json|text]
```

Example:

```sh
fenpod mark-install-complete --vm-name dev1
```

## Guest

### `guest-agent`

Upgrade the in-guest Fenpod agent, or open its web UI (dashboard, jobs, catalog, logs) signed in.

- Edition: Community · ⚠️ changes VMs/host

```sh
fenpod guest-agent upgrade [--vm-name NAME] | ui-bridge [--vm-name NAME] [--next /ui/PATH] [--no-open] [--ttl SECONDS]
```

Example:

```sh
fenpod guest-agent ui-bridge
```

### `guest-tools`

Show the Fenpod guest tools (agent, tray) status in a VM.

- Edition: Community · read-only

```sh
fenpod guest-tools [--vm-name NAME|--project DIR] [--no-probe] [--provision-check] [--format json|text]
```

Example:

```sh
fenpod guest-tools --vm-name dev1
```

### `check-guest`

Check that the guest agent answers and the guest is healthy.

- Edition: Community · read-only

```sh
fenpod check-guest [--vm-name NAME] [--project DIR] [--format json|text]
```

Example:

```sh
fenpod check-guest --vm-name dev1
```

### `guest-probe`

Probe the guest (OS, tools, agent) through the agent.

- Edition: Community · read-only

```sh
fenpod guest-probe [--vm-name NAME|--project DIR] [--format json|text]
```

Example:

```sh
fenpod guest-probe --vm-name dev1
```

### `guest-install-state`

Report which components are installed in the guest.

- Edition: Community · read-only

```sh
fenpod guest-install-state [--vm-name NAME|--project DIR] [--component C]… [--format json|text]
```

Example:

```sh
fenpod guest-install-state --vm-name dev1
```

### `guest-provision-check`

Check first-boot provisioning results in the guest.

- Edition: Community · read-only

```sh
fenpod guest-provision-check [--vm-name NAME|--project DIR] [--format json|text]
```

Example:

```sh
fenpod guest-provision-check --vm-name dev1
```

### `guest-inventory`

List installed programs, winget/choco packages and Windows features in the guest.

- Edition: Community · read-only

```sh
fenpod guest-inventory [--vm-name NAME|--project DIR] [--max-programs N] [--include-appx] [--no-winget] [--no-choco] [--no-features] [--format json|text]
```

Example:

```sh
fenpod guest-inventory --vm-name dev1 --no-features
```

### `guest-logs`

Read provisioning/agent logs from the guest.

- Edition: Community · read-only

```sh
fenpod guest-logs [--vm-name NAME|--project DIR] [--list] [--log NAME] [--all] [--lines N] [--format json|text]
```

Example:

```sh
fenpod guest-logs --vm-name dev1 --list
```

### `guest-service`

Manage Windows services in the guest.

- Edition: Community · ⚠️ changes VMs/host

```sh
fenpod guest-service list|status|start|stop|install|uninstall … [--vm-name NAME|--project DIR]
```

Example:

```sh
fenpod guest-service list --vm-name dev1
```

### `guest-recipe`

Run a built-in toolchain install recipe in the guest.

- Edition: Community · ⚠️ changes VMs/host

```sh
fenpod guest-recipe <dotnet|rust> [--vm-name NAME|--project DIR] [--format json|text]
```

Example:

```sh
fenpod guest-recipe dotnet --vm-name dev1
```

### `enable-rdp`

Enable Remote Desktop in the guest.

- Edition: Community · ⚠️ changes VMs/host

```sh
fenpod enable-rdp [--vm-name NAME|--project DIR] [--format json|text]
```

Example:

```sh
fenpod enable-rdp --vm-name dev1
```

### `watch-setup`

Follow Windows setup / provisioning progress live.

- Edition: Community · read-only

```sh
fenpod watch-setup [--vm-name NAME|--project DIR] [--interval SEC] [--max-iterations N] [--once] [--format json|text]
```

Example:

```sh
fenpod watch-setup --vm-name dev1
```

### `vm-screenshot`

Capture the VM screen to PNG.

- Edition: Community · read-only

```sh
fenpod vm-screenshot [--vm-name NAME|--project DIR] [--label L] [--keep-ppm] [--format json|text]
```

Example:

```sh
fenpod vm-screenshot --vm-name dev1
```

### `vm-input`

Send keyboard/mouse input to the VM console.

- Edition: **Pro** · ⚠️ changes VMs/host

```sh
fenpod vm-input key <combo>|type <text>|move <x> <y>|click <x> <y>
```

Example:

```sh
fenpod vm-input key ctrl-alt-delete
```

## Images & ISO

### `image`

Find, download, verify and repack Windows ISOs (install-browser, research-releases and analyze-iso-drop are Pro).

- Edition: Community · read-only

```sh
fenpod image list|list-local|local|show|recommend|guide|repack|resolve|resolve-index|search|download|download-recommended|verify|check-update|releases|fetch-manifest|install-browser|prune-repacked|pick-iso|research-releases|analyze-iso-drop …
```

Example:

```sh
fenpod image recommend
```

## Host

### `setup-host`

Check (and with --install, install) host prerequisites such as QEMU.

- Edition: Community · ⚠️ changes VMs/host

```sh
fenpod setup-host [--dry-run] [--install] [--strict] [--skip-qemu-check] [--format json|text]
```

Example:

```sh
fenpod setup-host --dry-run
```

### `host`

Host status, third-party licence acceptance, and host tool installation.

- Edition: Community · ⚠️ changes VMs/host

```sh
fenpod host legal show|accept|list | host status | host install …
```

Example:

```sh
fenpod host status
```

### `upgrade`

Upgrade the Fenpod CLI itself.

- Edition: Community · ⚠️ changes VMs/host

```sh
fenpod upgrade [--dry-run] [--format json|text]
```

Example:

```sh
fenpod upgrade --dry-run
```

### `cache`

Host-side network mirror for installers, toolchains, NuGet and npm.

- Edition: **Pro** · ⚠️ changes VMs/host

```sh
fenpod cache status|mirror|mirror-url-catalog|mirror-toolchain|mirror-vs-layout|mirror-nuget|mirror-npm …
```

Example:

```sh
fenpod cache status
```

### `saved-installs`

Installs kept so a rebuild skips Windows Setup and the software install: list or remove them.

Fenpod Pro keeps a finished install at two points and starts later builds from
the newest one that still fits:

1. **Windows alone**, right after a fresh install: Windows is shut down once and a
   copy of the disk is kept. Building the same VM again (same Windows media,
   answer file, disk size and firmware) starts from that copy instead of running
   Windows Setup. Kept for 30 days.
2. **Windows with the project's software**, right after the catalog software is
   installed on such a VM. A rebuild that asks for the same software (same
   packages, order, arguments, scripts and copied files) starts from here; the
   install step then only checks that everything is present. Kept for 7 days,
   because package managers install "latest" and a copy should not carry old
   versions for long.

Each VM gets its own full copy, so removing a saved install never affects a VM.
Two of each kind are kept; older ones are removed when a new one is saved.
`fenpod project up --no-saved-install` ignores them and runs Windows Setup.

| Variable | Purpose |
|----------|---------|
| `FENPOD_INSTALLED_DISK_CACHE` | `0` — never keep or reuse an install |
| `FENPOD_SAVED_INSTALL_DIR` | Where they are kept (default `~/.fenpod/saved-installs`) |
| `FENPOD_SAVED_INSTALL_MAX_AGE_DAYS` | How long Windows alone is reused (default **30**) |
| `FENPOD_SAVED_SOFTWARE_MAX_AGE_DAYS` | How long Windows with software is reused (default **7**) |
| `FENPOD_SAVED_INSTALL_KEEP` | How many of each kind are kept (default **2**) |

- Edition: **Pro** · ⚠️ changes VMs/host

```sh
fenpod saved-installs list [--format json|text] | remove KEY | clear
```

Example:

```sh
fenpod saved-installs list
```

### `remote`

Enrol and manage remote (managed) Windows hosts.

- Edition: **Pro** · ⚠️ changes VMs/host

```sh
fenpod remote init|package|list|status|doctor|revoke|complete-claim …
```

Example:

```sh
fenpod remote list
```

## Diagnostics

### `guest-boot-diag`

Diagnose a guest that does not boot or reach the agent (serial log, QEMU state).

- Edition: Community · read-only

```sh
fenpod guest-boot-diag [--vm-name NAME|--project DIR]
```

Example:

```sh
fenpod guest-boot-diag --vm-name dev1
```

### `diagnose`

Install diagnostics: explain why Windows setup or provisioning is stuck.

- Edition: **Pro** · read-only

```sh
fenpod diagnose …
```

Example:

```sh
fenpod diagnose --help
```

### `install-phase`

Classify Windows setup screenshots into install phases.

- Edition: **Pro** · read-only

```sh
fenpod install-phase classify|capture-reference|suggest|record --png FILE …
```

Example:

```sh
fenpod install-phase classify --png screen.png
```

### `agent-gate-checklist`

Run the agent gate checklist (G1-G15) and write evidence JSON; exits 1 on failure.

- Edition: Community · read-only

```sh
fenpod agent-gate-checklist [--vm-name NAME] [--project DIR] [--from-scratch]
```

Example:

```sh
fenpod agent-gate-checklist --vm-name dev1
```

## Licence & Pro

### `license`

Show licence status or activate a licence file.

- Edition: Community · read-only

```sh
fenpod license status|activate <file>
```

Example:

```sh
fenpod license status
```

### `sumex-staging`

Integrity record for downloaded Sumex validator installers.

- Edition: **Pro** · read-only

```sh
fenpod sumex-staging write --staging DIR [--url-tsv FILE] | verify --staging DIR [--validators FILE]
```

Example:

```sh
fenpod sumex-staging verify --staging ./staging
```

### `tardoc-validate`

Run TARDOC validation checks.

- Edition: **Pro** · read-only

```sh
fenpod tardoc-validate [--base-url URL] [--offline-only] [--integration-only] [--repo-root DIR] [--format text|json]
```

Example:

```sh
fenpod tardoc-validate --offline-only
```

## Tooling

### `json`

Read a field from JSON on stdin, for shell scripts (exists: exit 1 when missing/false).

- Edition: Community · read-only

```sh
fenpod json get PATH [--default VALUE] | json exists PATH  (reads JSON on stdin)
```

Example:

```sh
fenpod version --format json | fenpod json get version
```

### `validate-powershell`

Parse-check PowerShell scripts in the repository.

- Edition: Community · read-only

```sh
fenpod validate-powershell [--all|--changed|--staged] [--repo-root DIR]
```

Example:

```sh
fenpod validate-powershell --changed
```

