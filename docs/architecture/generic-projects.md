---
title: Generic Fenpod projects vs example workloads
description: How fenpod.toml, state/target.yaml, catalog merge, and guest_script keep the core product workload-agnostic.
editLink: https://github.com/fenpod/fenpod/edit/main/docs/architecture/generic-projects.md
---

# Generic Fenpod projects vs example workloads

Fenpod’s **core product** is disposable local Windows VMs driven by a **signed catalog** and **declarative state**. Application-specific stacks (Sumex validators, TARDOC REST, your own installers) belong in **Fenpod projects** under `projects/`, not in hardcoded orchestration paths.

## Layer model

```mermaid
flowchart TB
  subgraph harness ["Harness monorepo"]
    ORCH["fenpod CLI (Go)"]
    PUB["Public fenpod-catalog.json"]
    DRIVERS["Generic providers<br/>winget · exe · guest_script"]
  end

  subgraph project ["Project projects/my-app/"]
    TOML["fenpod.toml"]
    STATE["state/target.yaml"]
    MERGE["catalog.merge.json"]
    SCRIPTS["scripts/*.ps1"]
  end

  subgraph example ["Example packages - Fenpod Pro"]
    SUMEX["sumex-ref-env"]
    TARDOC["tardoc-engine"]
  end

  ORCH --> TOML
  ORCH --> STATE
  ORCH --> MERGE
  ORCH --> PUB
  ORCH --> DRIVERS
  MERGE --> SCRIPTS
  example -.->|mounted on share| project
```

## Layers

| Layer | Location | Responsibility |
|-------|----------|----------------|
| **Harness** | Monorepo checkout (`packages/fenpod` Go CLI, guest assets in `packages/windows-vm`, public `fenpod-catalog.json`) | VM lifecycle, guestcontrol, generic catalog drivers (`winget`, `exe`, `guest_script`, …) |
| **Project** | `projects/<name>/` with `fenpod.toml` | Workspace root, shares, VM name, optional `catalog.merge.json`, `state/target.yaml`, project `scripts/` |
| **Example packages (Fenpod Pro)** | `packages/sumex-ref-env`, `packages/tardoc-engine` (stub READMEs in the Community repository) | Scripts and tests **mounted on the harness share**; consumed by example projects, not shipped as product defaults |

## Project dependencies

One Fenpod project can depend on another project's catalog overlay via ``fenpod.toml``:

```toml
[dependencies]
projects = ["../shared-stack"]
```

At load time Fenpod merges dependency ``catalog.merge.json`` files **before** the current project's overlay (dependency packages first; local packages override on id collision). State files then reference shared bundles normally, e.g. ``bundle:shared-stack-workload`` before ``bundle:my-app-workload``.

Dependency projects should use ``script_root = "harness"`` with paths under ``projects/<name>/…`` so scripts resolve when consumed from a dependent workspace.

## Declarative contract (per project)

```text
projects/my-app/
  fenpod.toml              # harness + workspace + [catalog].merge + [state].file
  state/target.yaml        # windows.install + dependencies: + install:
  catalog.merge.json       # optional overlay (packages, bundles, guest_script)
  scripts/                 # project-owned PowerShell entry points
  manifest/                # project-owned data (URLs, JSON) copied into guest when needed
```

### QEMU NAT forwards (optional)

Declare host→guest TCP forwards in **`fenpod.toml`** (applied on **`create-vm`** / **`project up`**):

```toml
[network]
include_standard = true   # merge agent, RDP, and default validator port if missing

[[network.forward]]
name = "my-rest"
host_port = 34229
guest_port = 34229
```

With **`include_standard = true`** (default), project forwards are merged with the harness defaults (fenpod-agent **18080→8080**, RDP **3389**, validator port from env). Set **`include_standard = false`** when you want only the rules you list (you must include the agent forward if you rely on `fenpod automate`). Run **`fenpod project validate`** to print the effective list.

**`fenpod project up --apply-guest`** should:

```mermaid
flowchart LR
  A["1. Resolve state/target.yaml<br/>+ catalog.merge.json"] --> B["2. Host stage<br/>ISO + signed exe/msi"]
  B --> C["3. Guest apply<br/>winget · exe · guest_script"]
  C --> D["4. Verify<br/>provision check · probes"]
```

1. Resolve `state/target.yaml` against merged catalog (public + project overlay).
2. **Host:** download Windows ISO, stage signed `exe`/`msi` from catalog.
3. **Guest:** run catalog providers — `winget`, staged installers, and **`guest_script`** (PowerShell under `script_root: workspace` or `harness`).

No product code should call a workload by name (e.g. `Install-SumexValidators.ps1`) when the same step can be declared in **`catalog.merge.json`** and executed generically.


## Catalog hook: `post_script`

Run a **project or harness PowerShell script after** a normal catalog provider step succeeds (`winget`, `choco`, `exe`, `msi`, `zip`, …). Use this for service registration, REST `-setport`, or other post-install wiring without a separate `guest_script` package.

```json
"my-app": {
  "provider": "exe",
  "target": "guest",
  "versions": {
    "latest": {
      "url": "https://example.com/setup.exe",
      "filename": "setup.exe",
      "silent_args": ["/quiet"],
      "post_script": "scripts/register-service.ps1",
      "post_script_root": "workspace",
      "post_argv": ["-Port", "34229"],
      "post_copy": [{ "from": "manifest/rest.json", "to": "rest.json" }]
    }
  }
}
```

The host enriches catalog plans with `post_script_guest` (staged under `C:\ProgramData\fenpod\scripts\`) before **SetupComplete** (initial plan) or **`apply --guest`** (additional plan). `Install-FenpodCatalogPlan.ps1` invokes the hook immediately after each successful provider step.

Prefer **`post_script`** when the main install is still winget/exe/msi and you only need a short follow-up. Use **`guest_script`** when the whole step is custom logic with no catalog provider.

## Catalog provider: `guest_script`

For steps that are not winget or a static exe URL, declare a **`guest_script`** package:

```json
"my-step": {
  "provider": "guest_script",
  "target": "guest",
  "versions": {
    "latest": {
      "script": "scripts/my-step.ps1",
      "script_root": "workspace",
      "argv": ["-Flag"],
      "copy": [{ "from": "manifest/data.json", "to": "data.json" }]
    }
  },
  "default_version": "latest"
}
```

The `fenpod` host copies the script (and optional `copy` files) to `C:\ProgramData\fenpod\scripts\` and runs it via short-path `guestcontrol` (see ADR patterns in guest control module).

Project scripts may **delegate** to harness helpers under `packages/windows-vm/scripts/` or `packages/sumex-ref-env/` — that is an implementation detail of the example, not a special case in the core CLI.

## Live progress from your own guest scripts

Any script run by the guest agent (`guest_script`, `post_script`, `fenpod.guest-script` tasks) can report progress by printing lines such as:

```powershell
Write-Output '::progress percent=40 message="Copy web app to IIS"'
```

The agent turns them into the current step of the activity: the **guest tray** status card, the agent's **local web UI** (Dashboard / Progress) and the host's `deploy` progress all show the message and percentage while the script runs. `percent` and `message` are both optional; malformed lines are printed as normal output.

## Declarative host checks (`project verify`)

A `[[deploy.steps]] kind = "host-check"` step points at a TOML file (default `checks/host-checks.toml`) of `[[http]]` probes (`url`, `expect = ["2xx", "401"]`, `${VAR:-default}` expansion), `[[file]]` checks and `[[contains]]` checks. `fenpod project verify` runs them from the host, so "the site answers on the forwarded port" is part of the project, not a wiki page. See [onboarding — host verification](../onboarding.md).

## Example projects: Sumex + TARDOC (Fenpod Pro)

The Sumex/TARDOC projects show a real workload built only from project files. They are **Fenpod Pro** packs: in the Community repository the three directories below contain a stub README, and the commands in this section need a Pro build with the Pro overlay.

| Path | Role |
|------|------|
| `projects/sumex-tardoc-reference/` (Pro pack) | **Example + integration test fixture** — TARDOC-only download, `bundle:sumex-tardoc-workload`, `guest_script` + catalog `copy` |
| `projects/sumex-validators-full/` (Pro pack) | **Full stack** — all eight validators, REST install/start, `manifest/rest-services.json`, QEMU NAT forwards |
| `projects/tardoc-engine/` (Pro pack) | Host-side TARDOC checks only (`fenpod tardoc-validate`) against a running validator |
| [`projects/dev-minimal/`](https://github.com/fenpod/fenpod/tree/main/projects/dev-minimal), [`projects/e2e-test/`](https://github.com/fenpod/fenpod/tree/main/projects/e2e-test) | Generic dev / CI fixtures (Community) |

**Preferred entry** for the Sumex example (Fenpod Pro):

```bash
fenpod project up --project projects/sumex-tardoc-reference --apply-guest
```


**Day-2 service control** (after REST `-install`): `fenpod guest-service list`, `start`, `status`, `install` — agent SCM helpers for Sumex `*ValidatorServer*.exe` registration without re-running the full catalog.

**Not in core CLI:** `download-sumex`, `verify-sumex`, `start-validator`, Wine/Docker helpers, or Sumex-specific `automate` profiles. Use the example project; in Pro, Sumex staging is driven by the Go commands `fenpod sumex-staging write|verify` and `fenpod tardoc-validate` (the old `packages/sumex-ref-env` scripts are no longer needed).

## What `automate` does

- VM create / ISO / share wiring / wait for **fenpod-agent** ready (generic bootstrap).
- Optional dev UAC policy and sync of SYSTEM provisioning artifacts to the harness share.
- **Workload installs** are **`fenpod project up --apply-guest`** (catalog + `guest_script`).

## Related

- [ADR 0002 — CLI UX and declarative state](https://github.com/fenpod/fenpod/blob/main/docs/architecture/adr/0002-cli-ux-declarative-state.md)
- [Catalog](../catalog.md) — providers and `project up --apply-guest`
- [Getting started — Track C](../onboarding.md#track-c-sumex-tardoc-reference-vm-fenpod-pro-example) (Sumex example workload, Fenpod Pro)
