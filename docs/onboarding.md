---
title: Getting started
description: Onboarding for Fenpod — disposable local Windows VMs from macOS/Linux, prerequisites, and step-by-step tracks.
outline: deep
editLink: https://github.com/fenpod/fenpod/edit/main/docs/onboarding.md
---

# Getting started with Fenpod

This guide is the **recommended entry point**. It explains what the project is for, what you need on your machine, and **which steps to run in order** for your goal. Deeper reference material (install scripts, VM troubleshooting, env vars) is linked at each step — not dumped upfront.

**Related:** [Editions](editions.md) · [Install](https://fenpod.com/install) · [Windows ISO](https://fenpod.com/windows-iso) (before any VM) · [Repository README](https://github.com/fenpod/fenpod/blob/main/README.md).

---

## What Fenpod is (and is not)

| | |
|--|--|
| **Is** | A **CLI-native** tool (macOS / Linux) to create **disposable local Windows environments** for testing, debugging, and automation — QEMU guests, signed catalog, declarative `state/target.yaml`, scriptable from install to teardown. |
| **Is not** | A cloud VM platform or a generic hypervisor GUI. It does **not** grant licences for Windows or other third-party software: you bring your own ISO and follow the vendors' terms (see [licenses](licenses.md)). |
| **Example workload (Fenpod Pro)** | Sumex / TARDOC reference automation is documented here as a named example of a **Pro** workload ([Track C](#track-c-sumex-tardoc-reference-vm-fenpod-pro-example), [Track E](#track-e-parity-against-your-tardoc-service-fenpod-pro-example)). The Community repository only has stub READMEs for it. **Sumex binaries are never distributed** by Fenpod; see [licenses](licenses.md). |
| **CLI** | **`fenpod`** — orchestration, VM lifecycle, catalog/state, guest recipes, host checks. A single Go binary (no Python runtime). Pro builds add example-workload helpers such as **`fenpod sumex-staging`** / **`fenpod tardoc-validate`** (no Sumex `.exe` is ever shipped). |
| **Repo** | Community repo **`fenpod`** on GitHub; product name **Fenpod**. |

### Why local-first

Some workflows — patient data, proprietary integrations, regulated environments — should **not** be sent to shared CI runners, public cloud VMs, or remote hosted Windows desktops. Fenpod keeps **execution on your machine**: offline-capable, GUI-debuggable, under your governance. Use cases and comparisons: [Fenpod website](https://fenpod.com).

For the **optional Sumex / TARDOC example workload** (Fenpod Pro), read the [repository README — example workload](https://github.com/fenpod/fenpod/blob/main/README.md#example-workload-sumex--tardoc-not-part-of-the-core-product) after you pick a path below.

---

## Prerequisites (all paths)

Check these **before** following a track. Skipping a row is the most common reason later steps fail with cryptic errors.

| Requirement | Needed for | Notes |
|-------------|------------|--------|
| **Go 1.25+** | Building `fenpod` from a checkout (`./scripts/build-fenpod.sh`, `./install.sh` in a clone) | Not needed when you install a prebuilt release binary (`./install.sh --release` or the curl one-liner). No Python is required anywhere. |
| **git** | Clone-based install; Go-build fallback of the curl installer | Not required when the curl installer can download a release binary (`install.sh --release`). |
| **Network** | Clone, release download, ISO fetch, package downloads | For the Sumex example (Fenpod Pro), the Sumex binaries are **your** licence responsibility — see [licenses](licenses.md). |
| **QEMU 7.2+** | **Mandatory** for tracks **C**, **D** and **F** (any VM) | Needed on the host before `create-vm` / `project up`. `./install.sh` and **`fenpod setup-host --install`** install it when missing, or install it yourself. QEMU is free software (GPL-2.0): there is no licence to accept. See [QEMU (mandatory for VMs)](#qemu-mandatory-for-vm-tracks) below. |
| **Windows guest ISO** | **Mandatory** for tracks **C**, **D** and **F** | Must match **host OS + CPU** (Intel Mac / Linux x86_64 vs Apple Silicon / Linux arm64) and use **Windows 11 Pro** on client SKUs — see **[Windows installation ISO](https://fenpod.com/windows-iso)** (after QEMU, **before** `create-vm` / `automate`). |
| **Disk / RAM** | VM tracks | Tens of GB for ISO + VM disk; guest RAM per `image-manifest.json`. |

**Platform:** macOS and Linux hosts. CI runs the Linux jobs on every pull request and push to `main`; the macOS host tests and the Windows builds of the guest agent run weekly or on demand. Windows is not supported as the *host*.

### QEMU (mandatory for VM tracks)

Fenpod is built around **QEMU**. For any workflow that creates or drives a Windows guest (`automate`, `project up`, `fenpod image download`, …):

1. **Simplest:** install CLI + host tools together:
   ```bash
   ./install.sh          # from a clone (CLI + qemu/xorriso/p7zip when missing)
   # or: curl -fsSL …/install.sh | bash
   fenpod setup-host     # verify
   ```
   Use `--skip-host-tools` only for CI/offline.
2. **Already have `fenpod`:** `fenpod setup-host --install` (brew / apt / dnf / pacman for missing packages).
3. **QEMU only** (optional alternative):
   ```bash
   fenpod host status qemu      # is it installed, which version
   fenpod host install qemu     # macOS: brew install qemu; Linux: prints the install page
   ```
   On Linux, `fenpod setup-host --install` is the command that installs the distribution packages. QEMU is free software (GPL-2.0): there is no licence to accept.
4. Confirm **`qemu-system-* --version`** in a new shell.

| Host | Typical install |
|------|-----------------|
| **macOS** | `./install.sh`, `fenpod setup-host --install`, or Homebrew from a local tap (`brew install --HEAD "$USER/local/fenpod-go"`, see `packaging/README.md`; pulls qemu/xorriso/p7zip). |
| **Linux** | `./install.sh` / `fenpod setup-host --install`, or distro packages so **`qemu-system-*`**, **xorriso**, and **7z** are on `PATH`. |

**Exception (not for VM work):** Track **A** (offline tests only) and **CI** may run **`fenpod setup-host --skip-qemu-check`** with **`FENPOD_SKIP_QEMU_CHECK=1`**. Do **not** use that skip for tracks **C** or **D** — `automate` and `create-vm` **require** a working QEMU installation.

---

## Before you start

Want to see it first? The **[product tour](https://fenpod.com/tour)** has real recordings of every step, the CLI, the guest tray and the agent web UI.

| You need | Notes |
|----------|-------|
| **macOS or Linux** host with hardware virtualisation | Intel or Apple Silicon Mac; Linux x86_64 or aarch64 with KVM |
| **About 6 GB free RAM and 4 CPU cores** for the default guest | The default VM uses 4 GB and 4 vCPUs |
| **About 30 GB free disk** | A fresh Windows 11 guest is ~18 GB, plus the ISO |
| **A Windows ISO** | Fenpod finds and downloads it for you; see [Windows ISO](windows-iso.md) |
| **Time** | Measured on a Linux KVM workstation: Windows 11 ready about 30 minutes after `project up --from-scratch` (ISO already downloaded), then about 12 minutes to install the dev-minimal software bundle |

---

## Fast path: `fenpod quickstart`

**Community** (Apache-2.0) is the default open edition. Commands marked **(Pro)** in `fenpod help` need a Pro build. See [Editions](editions.md) and [licenses](licenses.md).

For a guided setup (project file, `state/target.yaml`, catalog stack), then your first VM:

```bash
curl -fsSL https://raw.githubusercontent.com/fenpod/fenpod/main/install.sh | bash
# or from a clone: ./install.sh
fenpod doctor                    # readiness + next steps
fenpod quickstart                # writes the project + state (no VM yet)
fenpod project up --from-scratch # downloads the ISO, installs Windows unattended, starts the guest agent
```

The wizard checks the host tools (the same checks as `fenpod setup-host`) and tells you what is missing; it installs nothing. Install missing tools with `fenpod setup-host --install`. `--skip-host-tools` skips the QEMU check, and `--yes` (`-y`) takes the defaults without prompting, for scripts.

Non-interactive (CI / state file only):

```bash
fenpod quickstart /path/to/workspace --yes --template dev-minimal --skip-vm --skip-host-tools
```

Host tools first, then the project and the VM, without prompts:

```bash
fenpod setup-host --install
fenpod quickstart . --yes --template dev-minimal
fenpod project up --from-scratch
```

The wizard runs the host checks, then writes `fenpod.toml` and `state/target.yaml` (image `win11pro`; for the default `dev-minimal` goal: `bundle:windows-app-testing`, PowerShell 7 and Windows Terminal). It never creates a VM: run `fenpod project up --from-scratch` next.

---

## Choose your path

Pick **one** track. Finish its steps in order before jumping to advanced docs.

```mermaid
flowchart TD
  start([What do you want to do?])
  start --> A[Contribute / run tests — no VM]
  start --> B[Install fenpod CLI only]
  start --> C[Sumex TARDOC reference VM - Pro example]
  start --> D[Generic Windows dev VM]
  start --> E[Test my own TARDOC REST API - Pro example]
  start --> F[Catalog-driven dev VM]

  A --> A1[Track A]
  B --> B1[Track B]
  C --> C1[Track C]
  D --> D1[Track D]
  E --> E1[Track E]
  F --> F1[Track F]
```

| Track | You want to… | VM? | Time (rough) |
|-------|----------------|-----|----------------|
| **[A — Contributor](#track-a-contributor-clone-and-tests-no-vm)** | Clone the repo, run the **offline** Go test suites, maybe extend code | No | ~10 min |
| **[B — CLI install](#track-b-install-clis-only)** | Install `fenpod` on the host without a full dev checkout | No* | ~5 min |
| **[C — Example: Sumex/TARDOC (Fenpod Pro)](#track-c-sumex-tardoc-reference-vm-fenpod-pro-example)** | Optional **example workload**, needs a Pro build and the Pro pack (validators you download; not shipped by Fenpod) | **Yes** — **QEMU required** | Hours (QEMU + ISO + Sumex downloads) |
| **[D — Generic Windows dev](#track-d-generic-windows-dev-vm)** | **Primary VM path** — Windows + host artifact HTTP for **.NET / Rust**, your apps | **Yes** — **QEMU required** | Hours (QEMU + ISO + install) |
| **[E — Parity vs your API (Fenpod Pro)](#track-e-parity-against-your-tardoc-service-fenpod-pro-example)** | Compare your REST implementation to Sumex / scenarios (`fenpod tardoc-validate`, Pro) | Maybe | Varies |
| **[F — Catalog-driven dev VM](#track-f-catalog-driven-windows-dev-vm)** | Declarative `state/target.yaml` + signed public catalog (Win11 + prerequisites) | **Yes** — QEMU required | ~1–2 h |

\*Track B installs the CLI only. Before **Track C** or **D**, you **must** install **QEMU** and a **Windows ISO** ([QEMU](#qemu-mandatory-for-vm-tracks), [Windows ISO](https://fenpod.com/windows-iso)). Use Track A or a clone if you need the full test suite or want to build from source.

**Not sure?** Start with **Track A** if you have the repo cloned already; use **Track B** if you only ran `curl | bash` and want to confirm `fenpod` works.

---

## Concepts (read once)

These terms appear in later steps and in **`fenpod manual`**.

| Term | Meaning |
|------|---------|
| **Harness** | This monorepo checkout (`packages/fenpod` Go CLI, guest assets in `packages/windows-vm/`, `examples/`, `projects/`). A release install (`install.sh --release` or the curl one-liner) ships the same guest assets in `~/.fenpod/runtime/current`, so no clone is needed; developers can point the binary at a checkout with `FENPOD_HARNESS_ROOT`. |
| **Workspace** | Your application tree. Often the **same directory** as the harness when you work in-repo; can be **separate** with **`fenpod.toml`** + dual shares. |
| **`fenpod.toml`** | Project file at the **workspace root**: harness path, workspace path, VM name, deploy steps. **Not** the same as JSON validator-state files. |
| **`automate`** | Legacy one-shot pipeline: ISO → VM → optional profile-specific steps. **Prefer** `fenpod project up --project … --apply-guest` when using `state/target.yaml`. |
| **`setup-host`** | Host checklist: tools, manifests, agent binary — **requires QEMU on PATH for VM work** (verifies `qemu-system-*`; with `--install` it installs missing QEMU / xorriso / p7zip through brew, apt, dnf or pacman). |
| **`FENPOD_*` env vars** | Optional overrides (share name, NAT ports, profile). Short prefix only — see [defaults in BRANDING.md](https://github.com/fenpod/fenpod/blob/main/docs/BRANDING.md#defaults). |
| **Three “state” ideas** | (1) **`fenpod.toml`** + **`state/target.yaml`** = desired stack (catalog aliases, `install:` specs). (2) **JSON state files** = `validate-state` / `plan-state` / `apply-state`. (3) **`.cache/fenpod/last-run.json`** = apply bookkeeping. |
| **Public catalog** | **`fenpod-catalog.json`** served from <https://fenpod.com> (signed `.sig`, APT-style **`catalog source`** overlays). See **[Fenpod catalog](https://fenpod.com/catalog)**. |

### Host verification steps (`fenpod project verify`)

`project verify` runs the host-side `[[deploy.steps]]` of `fenpod.toml` in order and stops at the first failure:

| Kind | Runs |
|------|------|
| **`host-check`** | A declarative TOML file (`recipe`, default `checks/host-checks.toml`): `[[http]]` probes (`url` with `${VAR:-default}`, `expect = ["2xx", "401"]`), `[[file]]` (exists, optional `executable = true`) and `[[contains]]` (`any_line`). No test code needed — preferred for new projects. Example: `projects/my-project/checks/host-checks.toml`. |
| **`host-script`** | A shell script relative to the workspace (or harness), with `FENPOD_PROJECT_DIR` / `FENPOD_HARNESS_ROOT` set; extra `project verify -- args` are passed through. |
| **`host-pytest`** | **Retired** (Python removed 2026-11-17): `project verify` fails with a clear error. Convert the step to `host-check` (declarative TOML) or `host-script`. |

---

## Track A: Contributor (clone and tests, no VM)

**Goal:** Verify the checkout and run tests **without** QEMU.

### Steps

1. **Clone** and enter the repo:
   ```bash
   git clone https://github.com/fenpod/fenpod.git
   cd fenpod
   ```

2. **Build the CLI** (Go **1.25+**; no Python or virtualenv):
   ```bash
   ./scripts/build-fenpod.sh            # → bin/fenpod
   export PATH="$PWD/bin:$PATH"        # or call ./scripts/fenpod, which auto-builds
   ```
   With the private Pro overlay synced, `bin/fenpod` is Pro-capable; without a license it behaves as Community.

3. **Confirm the CLI** (no QEMU required):
   ```bash
   fenpod version --format json
   fenpod --help
   ```

4. **Run offline tests** (expected: exit code 0):
   ```bash
   ./scripts/run-tests.sh               # all offline suites (Go agent + host, smoke, TARDOC when Pro)
   ./scripts/run-tests.sh --quick       # faster: Go agent + Go host tests
   ```

5. **CI-only — skip QEMU check** (Track A / automated runners **only**; **not** valid before VM work):
   ```bash
   FENPOD_SKIP_QEMU_CHECK=1 fenpod setup-host --skip-qemu-check
   fenpod tardoc-validate --offline-only   # Fenpod Pro only (TARDOC example workload)
   ```

### You are done when

- `./scripts/run-tests.sh` exits 0.
- `fenpod version --format json` prints a version.

### Next

- **Track D** for a generic dev VM, or **Track C** only for the optional Sumex/TARDOC example (Fenpod Pro).
- [Architecture notes](https://github.com/fenpod/fenpod/tree/main/docs/architecture) (in-repo) for risks and ADRs.

---

## Local VM end-to-end testing (e2e)

**Goal:** Prove the full Fenpod pipeline on **your machine** (QEMU + Windows guest). This is **not** run in GitHub CI — see [e2e-local.md](e2e-local.md).

| Tier | When | Command |
|------|------|---------|
| **1** | Every commit / CI | `./scripts/run-tests.sh` (Go only, no VM) |
| **2** | VM already running | `./scripts/e2e-qemu-local.sh --skip-vm` (Go CLI gates: guest agent ping, destroy-vm dispatch) |
| **3** | First-time or full rebuild | `./scripts/e2e-qemu-local.sh` (uses [`projects/test/`](https://github.com/fenpod/fenpod/tree/main/projects/test) unless `FENPOD_PROJECT_DIR` points elsewhere) |

After the first Tier 3 run, use **`./scripts/e2e-qemu-local.sh --skip-vm`** for a faster Tier 2 gate. Prerequisites match **Track D** below (QEMU + correct Windows ISO).

---

## Track B: Install CLIs only

**Goal:** the `fenpod` binary on your PATH **without** necessarily cloning the full repo for development.

### Steps

1. **Read** [Install](https://fenpod.com/install). Before **Track C** or **D**, complete [QEMU (mandatory)](#qemu-mandatory-for-vm-tracks) and the [Windows ISO](https://fenpod.com/windows-iso) guide — both are **required** for VM automation.

2. **Run the installer** (pick one):
   ```bash
   # Remote: GitHub Release binary + runtime bundle (guest assets, Windows agent) in
   # ~/.fenpod/runtime/current - no clone needed; else shallow clone + Go build
   # Pin a version with FENPOD_RELEASE_TAG=v0.1.0; force the release with: bash -s -- --release
   curl -fsSL https://raw.githubusercontent.com/fenpod/fenpod/main/install.sh | bash

   # From an existing clone
   ./install.sh
   ```

3. **Verify**:
   ```bash
   fenpod version --format json
   which fenpod
   fenpod setup-host
   ```

4. **Optional:** re-run `fenpod setup-host --install` if qemu/xorriso/p7zip are still missing (see [Install](https://fenpod.com/install)).

### You are done when

- `fenpod --help` works in a new shell.

### Next

- Clone the repo and follow **Track A** to build from source and run the test suites.
- **Track D** for a generic dev VM, or **Track C** only if you need the Sumex/TARDOC example (**QEMU mandatory**).

---

## Track C: Sumex TARDOC reference VM (Fenpod Pro example)

**This track needs Fenpod Pro.** It is kept in this guide as a named example of a Pro workload. The Sumex/TARDOC project packs live in the private Pro overlay (`packages/fenpod/pro/workloads/`); a Community checkout only has stub READMEs in `projects/sumex-tardoc-reference`, `projects/sumex-validators-full`, `projects/tardoc-engine`, `packages/sumex-ref-env` and `packages/tardoc-engine`, so steps 4 to 6 below do not work there. With access to the overlay: `./scripts/sync-pro-overlay.sh pull`, then a Pro build (`./scripts/release-edition.sh pro`). See [Community vs Pro](editions.md).

**Goal:** Optional **example application** — a repeatable Sumex TARDOC reference environment (guest validators, REST on host port **34228** by default). This is **not** required for generic Windows dev ([Track D](#track-d-generic-windows-dev-vm)).

**Sumex validator binaries are not shipped by Fenpod.** You download them from Sumex under your licence into gitignored `bin/sumex-staging/` (see [licenses](licenses.md)).

### Before you start

- Complete **Track A** or **Track B** so `fenpod` is available.
- **Install QEMU 7.2+** on the host — **mandatory** ([QEMU section](#qemu-mandatory-for-vm-tracks)). Confirm `qemu-system-* --version`.
- Plan time for **Windows ISO** and **Sumex installer** downloads (installers from Sumex only — never from this repo or its releases).
- **Obtain the correct Windows ISO** using **[Windows installation ISO](https://fenpod.com/windows-iso)** (required on Apple Silicon: **Win11 ARM64**, not Server x64).

### Steps

1. **From the repo root** (Pro-capable `fenpod` on PATH, e.g. `./scripts/build-fenpod.sh` with the overlay synced):
   ```bash
   cd /path/to/fenpod
   ```

2. **Host checklist** (installs missing host packages — qemu/xorriso/p7zip — with `--install` and verifies them):
   ```bash
   fenpod setup-host --install
   ```
   Fix anything reported. If **QEMU** / **`qemu-system-*`** is missing, **stop** and install QEMU before continuing — do not use `--skip-qemu-check` for this track.

3. **Obtain the Windows installation ISO** (do not skip — wrong platform or edition is the #1 VM failure):
   - Follow **[Windows installation ISO](https://fenpod.com/windows-iso)** (Intel Mac, Apple Silicon, Linux x86_64, Linux aarch64; **Pro** on client ISOs), or at minimum:
   ```bash
   fenpod image recommend
   fenpod image guide --format full    # platform matrix + Microsoft links
   fenpod image download-recommended # when manifest URLs are valid
   fenpod image resolve-index /path/to/your.iso   # confirm Windows 11 Pro
   # or: place exactly one *.iso in packages/windows-vm/iso-drop/
   ```
   Confirm **`ISO_MANIFEST_ID`**: `ws2022-eval-x64` (Sumex on **amd64** hosts) or `win11-client-arm64` (**arm64**); use `win11-client-x64` + **`dev-minimal`** for Intel Mac / Linux x86_64 dev desktops.

4. **Run the example project** (Pro pack, present after `sync-pro-overlay.sh pull`; long-running; declarative stack in `state/target.yaml` + `catalog.merge.json`):
   ```bash
   export FENPOD_PROJECT_DIR="$PWD/projects/sumex-tardoc-reference"
   fenpod project validate
   fenpod project state plan          # optional: inspect resolved bundle + guest_script steps
   fenpod project up --apply-guest
   ```
   This applies packages of the public catalog (the VC++ runtimes and 32-bit ACE, listed as `dependencies:`) and **project-owned** `guest_script` steps (download/install validators, start REST) — not hardcoded Sumex names in the core CLI.

   For generic dev without Sumex, use **Track D** and **`projects/dev-minimal`**.

5. **Confirm REST** (when automate finishes — URL may vary slightly):
   ```bash
   curl -sS -o /dev/null -w "%{http_code}\n" \
     "http://127.0.0.1:34228/tardocValidatorServer100" || true
   ```

6. **Run integration tests** against the reference (guest / server must be up):
   ```bash
   fenpod tardoc-validate --integration-only   # Fenpod Pro
   ```

### You are done when

- Guest VM is running and integration tests pass (or you can call the REST URL successfully).
- You understand the default NAT forward (**34228**) from the [windows-vm README](https://github.com/fenpod/fenpod/blob/main/packages/windows-vm/README.md).

### If something fails

- Run **`fenpod manual`** for smaller legacy steps, or re-run **`fenpod project state apply --guest`** after fixing guest issues.
- See [windows-vm README — troubleshooting](https://github.com/fenpod/fenpod/blob/main/packages/windows-vm/README.md).
- Do **not** skip QEMU install or use an x86 ISO on ARM hosts.

### Next

- **Track E** for parity against your own service.
- Staging and licensing of the Sumex installers are documented in the Pro pack itself (`packages/sumex-ref-env` in the Pro overlay; the Community file is a stub).

---

## Track D: Generic Windows dev VM

**Goal:** A Windows VM with the repo (or workspace) mounted for **.NET / Rust** development — **without** Sumex downloads or the validator server.

### Steps

1. Prerequisites: **QEMU** (mandatory), a Windows ISO, and `fenpod` installed. Complete [QEMU](#qemu-mandatory-for-vm-tracks) and **[Windows installation ISO](https://fenpod.com/windows-iso)** first.

2. **Host checklist:**
   ```bash
   fenpod setup-host --install
   ```

3. **Automate with dev profile:**
   ```bash
   fenpod project up --project projects/dev-minimal --from-scratch
   ```
   Or the one-shot pipeline without a project: `fenpod automate --from-scratch`.

4. **After the guest is up**, optional guest recipes:
   ```bash
   fenpod guest-recipe dotnet
   # or
   fenpod guest-recipe rust
   ```

### You are done when

- VM boots and the shared folder is visible in the guest (`http://10.0.2.2:18765/harness` — artifact HTTP in [BRANDING.md — defaults](https://github.com/fenpod/fenpod/blob/main/docs/BRANDING.md#defaults)).

### Next

- [windows-vm README](https://github.com/fenpod/fenpod/blob/main/packages/windows-vm/README.md) for NAT, SSH, ARM64 notes.
- **Project mode** below if your code lives outside this repo.

---

## Track F: Catalog-driven Windows dev VM

**Goal:** Use the **signed public catalog** and a **declarative state file** to plan and apply host-side setup (Windows 11 Pro ISO + staged prerequisites) — without memorizing package URLs.

### Before you start

- **Track B** or **A** so `fenpod` is installed.
- **QEMU** installed and `qemu-system-*` on PATH ([QEMU section](#qemu-mandatory-for-vm-tracks)).
- Read **[Fenpod catalog](https://fenpod.com/catalog)** (signatures, sources, downloads).

### Steps

1. **Health check and refresh remote manifests:**
   ```bash
   fenpod doctor
   fenpod update
   fenpod catalog list
   fenpod trust key list    # includes winbox-official-2026
   ```

2. **Create a workspace** (in your app repo or a test directory):
   ```bash
   fenpod project init
   fenpod project state init
   ```

3. **Build desired state** (catalog aliases and bundles):
   ```bash
   fenpod project state add win11pro
   fenpod project state add bundle:windows-app-testing   # recommended for Mac/Linux → Windows app testing
   # Or: fenpod project state add bundle:dev-minimal-cli | bundle:dev-polyglot | bundle:dotnet-ci-headless
   # Sumex/TARDOC example workload: Fenpod Pro pack (projects/sumex-tardoc-reference/ is a stub in Community)
   fenpod project state show
   ```
   See **[catalog examples](catalog.md#examples-at-a-glance)** (bundles, JSON snippets, sample `state/target.yaml` files).

4. **Plan and apply host convergence** (ISO download + verified exe staging):
   ```bash
   fenpod project state plan
   fenpod project state apply --dry-run
   fenpod project state apply
   ```

5. **Bring the stack up** (state-driven host + optional guest catalog):
   ```bash
   fenpod project up --from-scratch --apply-guest
   ```
   Reads `state/target.yaml`, runs host ISO/catalog staging, boots the VM, then applies **winget**, staged **exe/msi**, and project **`guest_script`** steps when declared in catalog merge. Use `fenpod project up --dry-run` to plan first.

   For the **Sumex/TARDOC example** (Fenpod Pro, not generic dev), use the Pro project pack `projects/sumex-tardoc-reference` instead of ad-hoc `fenpod project state add` lines; see [Track C](#track-c-sumex-tardoc-reference-vm-fenpod-pro-example).

   Or step-by-step: `fenpod manual` / `fenpod project up --project projects/dev-minimal --from-scratch`.

### Optional: team catalog overlay

```bash
fenpod catalog source add team ./catalog/team-overlay.json --project --priority 50
fenpod update
```

### You are done when

- `fenpod project state plan` shows resolved `win11pro` and install specs.
- `fenpod project state apply` reports host steps OK (or planned under `--dry-run`).
- VM track proceeds with a verified ISO in cache or `iso-drop/`.

### Next

- **[Fenpod catalog](https://fenpod.com/catalog)** — sources, trust keys, maintainer signing.
- **Track C** only if you need the optional Sumex TARDOC **example** stack in the guest (Fenpod Pro).

---

## Track E: Parity against your TARDOC service (Fenpod Pro example)

**This track needs Fenpod Pro** (`fenpod tardoc-validate` is a Pro command); it continues the Sumex/TARDOC example of Track C.

**Goal:** Run the same **scenarios** against Sumex’s reference and **your** HTTP endpoint.

### Prerequisites

- You have a **running TARDOC REST API** (or will use the optional Sumex example from **Track C** as the baseline).
- **Track A** completed and a **Pro-capable** `fenpod` (TARDOC checks are a Fenpod Pro workload: `fenpod tardoc-validate`).

### Steps

1. **Skim** `fenpod tardoc-validate --help` (modes: `--offline-only`, `--integration-only`; parity runs when `TARDOC_SHADOW_URL` is set).

2. **Point tests at your base URL** (example):
   ```bash
   export TARDOC_VALIDATOR_BASE_URL='http://127.0.0.1:34228/tardocValidatorServer100'
   export TARDOC_SHADOW_URL='https://your-service.example/tardoc'
   ```

3. **Run parity** (integration checks include the shadow comparison when `TARDOC_SHADOW_URL` is set):
   ```bash
   fenpod tardoc-validate --integration-only
   ```

4. **Normative behaviour:** the TARDOC implementation spec ships with the Pro pack (`packages/tardoc-engine/docs/official/` in the Pro overlay; not in the Community repository).

### You are done when

- You understand which failures are **spec** vs **environment** vs **parity drift**.

---

## Project mode (workspace outside this repo)

Use this **after** you understand **Track D** (or **C**) — not as a first step.

When your application lives **outside** the monorepo:

1. Add **`fenpod.toml`** at the **workspace root** (see examples under [`projects/`](https://github.com/fenpod/fenpod/tree/main/projects)).
2. Run `fenpod project validate` then `fenpod project up`, or pass `--project /path/to/workspace` (also `-C`) after the subcommand, e.g. `fenpod project up --project /path/to/workspace`.
3. QEMU mounts **two shares**: harness checkout + workspace.

**Examples in-repo:** `projects/dev-minimal`, `projects/e2e-test` (generic). `projects/sumex-tardoc-reference` is the Sumex/TARDOC example of Fenpod Pro: a stub README in Community.

---

## Operator command reference

For **step-by-step commands** without re-reading this page:

```bash
fenpod manual
```

That guide mirrors the automate pipeline as discrete commands (`setup-host`, `fenpod image download`, `create-vm`, …). It does **not** replace the prerequisites and path choice above.

---

## Documentation map

| Document | When to read it |
|----------|-----------------|
| **This page** | First visit; picking a path |
| **[e2e-local.md](e2e-local.md)** | Local VM end-to-end tiers, `scripts/e2e-qemu-local.sh` (Go CLI gates) |
| [Fenpod website](https://fenpod.com) | Use cases, comparison with other tools, Fenpod Pro |
| [Fenpod catalog](https://fenpod.com/catalog) | Public catalog, signatures, `fenpod project state add`, declarative state |
| [Windows installation ISO](https://fenpod.com/windows-iso) | **Before any VM** — choose, download, place the `.iso` |
| [Install](https://fenpod.com/install) | curl / release binary / Homebrew details |
| [BRANDING.md](https://github.com/fenpod/fenpod/blob/main/docs/BRANDING.md) | Naming, `FENPOD_*`, binary and package names (in-repo) |
| [windows-vm README](https://github.com/fenpod/fenpod/blob/main/packages/windows-vm/README.md) | VM troubleshooting, NAT, ARM64 |
| [projects/README](https://github.com/fenpod/fenpod/blob/main/projects/README.md) | Projects in the repository, and which ones are Fenpod Pro packs (stubs in Community) |
| [docs/architecture/](https://github.com/fenpod/fenpod/tree/main/docs/architecture) | Risks and ADRs (in-repo) |

---

## Licence and data

Official tariff data and Sumex binaries are subject to **their** terms. Use evaluation Windows images and validators only as permitted by Microsoft and Sumex. See [licenses](licenses.md).
