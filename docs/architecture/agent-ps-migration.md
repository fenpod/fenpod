# Agent tasks and PowerShell migration policy

This document describes how **structured Go tasks** in `packages/fenpod-agent` relate to remaining **PowerShell harness scripts** in `packages/windows-vm/`, and what is still gated on live QEMU evidence.

**Related:** [Fenpod Guest Automation Agent — Specification](fenpod-guest-automation-agent-design.md) (§12 task mapping, §18.2 validation gate), [dual-backend-history.md](dual-backend-history.md) (historical dual-backend notes).

## Decision status (2026-10)

| Question | Status |
|----------|--------|
| **WinRM vs agent as guest control plane** | **Decided and shipped** — agent-only. WinRM backend + `pywinrm` removed (2026-10, before this repository's public history). `FENPOD_GUEST_EXEC` is ignored. |
| **§18.2 live G1–G14 (existing VM)** | **Done** 2026-10-06 — first automated pass on pre-scratch VM. |
| **§18.2 scratch QEMU sign-off** | **Done** 2026-10-06 — first scratch `gate-20261006T071412Z.json`; post-§18.3 restamp `gate-20261006T095914Z.json` + `last-scratch-green.json` (`from_scratch: true`). |
| **Delete guest orchestration `.ps1` (§18.3)** | **Done** 2026-10-06 — ISO ships agent bootstrap + specialize copy; catalog/RDP/virtio/provision PS removed. Remaining: `Stage-FenpodProvisioning.ps1`, `Fenpod-SetupLog.ps1`, `Tail-FenpodGuestLogs.ps1`, recipes, project `guest_script` / `post_script`. |

Do **not** reintroduce WinRM. Guest orchestration is agent tasks; remaining PowerShell is specialize copy, recipes, and project `guest_script` / `post_script`.

## Control-plane overview

```mermaid
flowchart TB
  HOST["Host fenpod CLI<br/>Go (packages/fenpod)"]
  subgraph guest ["Windows guest VM"]
    AGENT["fenpod-agent :8080"]
    PS["PowerShell harness<br/>legacy until section 18.2"]
    SVC["Windows services<br/>winget · installers"]
  end

  HOST -->|Agent :18080 NAT| AGENT
  AGENT -->|structured tasks| SVC
  AGENT -.->|opt-in fallback / post_script| PS
  PS --> SVC
```

---

## Policy

1. **Guest exec is agent-only.** Host always uses `AgentGuestExecBackend` (NAT `:18080→8080`). Do not add a second guest backend.
2. **Implement agent tasks first.** New guest orchestration behavior lands in Go (`packages/fenpod-agent/internal/tasks/`, `internal/catalog/`). Do not extend PowerShell orchestration scripts for new features.
3. **Specialize copy may still use PowerShell.** `Stage-FenpodProvisioning.ps1` + `Fenpod-SetupLog.ps1` copy the ISO to `C:\Provisioning\fenpod`. Catalog/RDP/virtio orchestration is Go (`fenpod-agent bootstrap`).
4. **Keep project `guest_script` / `post_script` and recipes.** Those are workload hooks, not the guest control plane.

```mermaid
flowchart LR
  subgraph shipped ["Shipped default"]
    AG["AgentGuestExecBackend"]
    T1["FENPOD_AGENT_USE_TASKS on"]
    GO["Go structured tasks"]
    AG --> T1 --> GO
  end

  subgraph optional ["Opt-in only"]
    FB["FENPOD_AGENT_TASKS_FALLBACK=1"]
    PS1["PS harness scripts"]
    GO -->|failure| FB
    FB --> PS1
  end
```

Structured tasks are **on by default**. PowerShell orchestration fallback is **removed** (`agent_tasks_fallback_enabled()` always returns false).

---

## Environment variables

| Variable | Default | Purpose |
|----------|---------|---------|
| `FENPOD_GUEST_EXEC` | ignored | Historical; factory always selects agent. Safe to unset. |
| `FENPOD_AGENT_USE_TASKS` | **on** | When unset/`1`/`true`, host calls `POST /v1/tasks/{type}` for supported flows. Set `0`/`false` to force raw jobs / PS paths where still wired. |
| `FENPOD_AGENT_TASKS_FALLBACK` | ignored | Always false after §18.3. |
| `FENPOD_AGENT_TOKEN` | from ISO / `~/.fenpod/qemu/<VM>/.fenpod/agent-token.txt` | Bearer token for authenticated agent API calls. |
| `FENPOD_AGENT_BINARY` | built artifact | Override path to `fenpod-agent.exe` when staging provisioning ISO. |
| `FENPOD_AGENT_BUILD` | `1` | Build agent binary during provisioning ISO build when set. |
| `FENPOD_AGENT_REQUIRED` | off | Fail ISO build if agent binary missing. |

Helper functions: `env.AgentUseTasks()` and `env.AgentTasksFallbackEnabled()` in `packages/fenpod/internal/env/env.go` (formerly `fenpod_env.py` in the removed Python host).

**Example live gate run:**

```bash
export FENPOD_AGENT_USE_TASKS=1
export FENPOD_AGENT_TASKS_FALLBACK=0   # strict agent path
./scripts/e2e-agent-qemu-local.sh --from-scratch --apply-guest
# or: ./scripts/e2e-qemu-local.sh --from-scratch --apply-guest
```

---

## Guest bootstrap sequence

```mermaid
sequenceDiagram
  participant H as Host fenpod
  participant ISO as Provisioning ISO
  participant G as Windows guest
  participant SC as SetupComplete.cmd
  participant A as fenpod-agent service

  H->>ISO: build-provisioning-iso<br/>(agent.exe + config + token)
  H->>G: create-vm + attach ISO
  G->>G: specialize copy to C:/Provisioning/fenpod
  G->>SC: SYSTEM bootstrap
  SC->>A: "fenpod-agent bootstrap --install-service"
  A->>A: listen 0.0.0.0:8080
  H->>A: NAT GET /v1/health + /v1/info
  H->>A: POST /v1/tasks/fenpod.catalog-plan
```

---

## Structured task types → PowerShell equivalents

All types are registered in `packages/fenpod-agent/internal/tasks/registry.go` (`DefaultAllowedTasks`) and `handlers.go`. The setup profile (`SetupAllowedTasks`) exposes a subset during bootstrap.

| # | Go task type | Mode | PowerShell / legacy equivalent | Notes |
|---|--------------|------|--------------------------------|-------|
| 1 | `artifact.fetch` | sync | Artifact HTTP pull via `Sync-FenpodHarnessDiagnostics.ps1` / host copy | Agent fetches from `http://10.0.2.2:18765/…` |
| 2 | `archive.extract` | sync | Zip step in `Apply-CatalogPackage.ps1` / `Fenpod-UnattendedInstall.ps1` | `.zip` only today |
| 3 | `windows.registry-set` | sync | `Apply-DevUacPolicy.ps1`, `set-uac-never-notify-dev.ps1` | HKLM value writes |
| 4 | `windows.registry-import` | sync | `Apply-DevUacPolicy.ps1` (`.reg` import) | |
| 5 | `windows.install-exe` | async | `Invoke-FenpodExeInstall` in `Fenpod-UnattendedInstall.ps1` | Used by catalog `exe` provider |
| 6 | `windows.install-msi` | async | `Invoke-FenpodMsiInstall` in `Fenpod-UnattendedInstall.ps1` | Catalog `msi` provider |
| 7 | `windows.winget-install` | async | `winget install …` in `Fenpod-UnattendedInstall.ps1` | Catalog `winget` provider |
| 8 | `fenpod.catalog-package` | async | `Apply-CatalogPackage.ps1` | Single package step + provider dispatch |
| 9 | `fenpod.catalog-plan` | async | `Install-FenpodCatalogPlan.ps1`, `Launch-FenpodCatalogPlan.ps1` | Full plan batch |
| 10 | `fenpod.guest-provision-check` | sync | `Check-GuestProvision.ps1` | Also complements `GET /v1/ready` |
| 11 | `fenpod.enable-rdp` | sync | `Enable-FenpodRemoteDesktop.ps1` | SetupComplete / FirstLogon |
| 12 | `fenpod.install-virtio-drivers` | sync | `Install-FenpodQemuVirtioGuest.ps1` | QEMU virtio guest bundle |
| 13 | `windows.service-list` | sync | `Invoke-FenpodGuestService.ps1 -Action List` | |
| 14 | `windows.service-status` | sync | `Invoke-FenpodGuestService.ps1 -Action Status` | |
| 15 | `windows.service-start` | sync | `Invoke-FenpodGuestService.ps1 -Action Start` | |
| 16 | `windows.service-stop` | sync | `Invoke-FenpodGuestService.ps1 -Action Stop` | |
| 17 | `fenpod.guest-url-catalog` | async | `Install-GuestUrlCatalog.ps1` | Catalog `guest_url_catalog` provider |
| 18 | `fenpod.software-inventory` | sync | `Get-GuestSoftwareInventory.ps1` | Prefer agent; PS fallback only |
| 19 | `fenpod.probe-plan` | sync | `Get-GuestInstallState.ps1`, `Check-GuestProvision.ps1`, `Test-FenpodGuestHostChannel.ps1` | Host loads YAML plans; agent runs generic primitives |
| 20 | `fenpod.optional-features-apply` | async-capable sync | IIS feature enable scripts | DISM optional feature install + optional stamp |

**Not yet structured tasks (still PowerShell / raw jobs):**

| Catalog / flow | Interim path |
|----------------|--------------|
| `choco`, `choco_bootstrap`, `scoop`, `scoop_bootstrap` | Provider logic in `Fenpod-UnattendedInstall.ps1` or `POST /v1/jobs` |
| `guest_script` | `guest_run_harness_script` + project `.ps1` |
| `post_script` | Per-package PS hook after provider step — see parity gaps |
| `Run-SetupComplete.ps1` | **Cut over:** `SetupComplete.cmd` → `fenpod-agent bootstrap --provisioning-root` only. |

---




## Probe plans (YAML)

Domain-specific install/diagnostic checks live in **declarative YAML** on the host; the agent implements only generic primitives (`file_stamp`, `service`, `optional_features`, `http_get`, etc.).

| Plan | Location |
|------|----------|
| Provision bootstrap | `packages/windows-vm/probes/provision-bootstrap.yaml` |
| Host channel | `packages/windows-vm/probes/channel-probe.yaml` |
| Project install state | `projects/<name>/probes/install-state.yaml` (generic fallback under `packages/windows-vm/probes/`) |

Host helper: `packages/fenpod/internal/agent/probe.go` loads YAML and posts `fenpod.probe-plan` (formerly `fenpod_orchestrator.drivers.guest.probe_plan`).

## Deprecated generic harness scripts

Do **not** extend these PowerShell entry points for new behavior. Add or extend Go agent tasks instead; host wiring is in `agent_native_tasks.py`.

| Harness script | Agent task | Audit log |
|----------------|------------|-----------|
| `Check-GuestProvision.ps1` | `fenpod.probe-plan` + `probes/provision-bootstrap.yaml` | `task-history.jsonl` (sync) |
| `Get-GuestInstallState.ps1` | `fenpod.probe-plan` + project `probes/install-state.yaml` | `task-history.jsonl` (sync) |
| `Get-GuestSoftwareInventory.ps1` | `fenpod.software-inventory` | `task-history.jsonl` (sync) |
| `Test-FenpodGuestHostChannel.ps1` | `fenpod.probe-plan` + `probes/channel-probe.yaml` | `task-history.jsonl` (sync) |
| `enable-iis-aspnet.ps1` | `fenpod.optional-features-apply` + `probes/iis-enable-agent.yaml` | `task-history.jsonl` (sync) |
| `Invoke-FenpodGuestService.ps1` | `windows.service-*` | async job history |

Sync diagnostic tasks persist structured JSON in `task-history.jsonl` under the agent workdir (`C:\ProgramData\FenpodAgent\logs\task-history.jsonl`). View via agent UI **Jobs** or host `fenpod guest-logs`.

## Parity gaps

These are intentional or in-progress gaps where the agent path **defers to PowerShell** even when `FENPOD_AGENT_USE_TASKS=1`.

```mermaid
flowchart TD
  REQ["Host requests agent task"]
  REQ --> TASK["Go task handler"]
  TASK -->|success| DONE["Complete"]
  TASK -->|parity gap| GAP{"Known gap?"}
  GAP -->|post_script staging| PS["Run PS hook on guest"]
  GAP -->|software-inventory edge| PS
  GAP -->|choco/scoop/guest_script| PS
  GAP -->|task failure + fallback on| PS
  GAP -->|fallback off| FAIL["Fail closed"]
  PS --> DONE
```

### `post_script` in catalog plans

- **PS behavior:** After winget/choco/exe/msi/zip succeeds, `Apply-CatalogPackage.ps1` / plan scripts run an optional `post_script` hook staged to `C:\ProgramData\fenpod\scripts\`.
- **Agent behavior:** `fenpod.catalog-plan` and `fenpod.catalog-package` run `post_script` / `post_script_guest` hooks via PowerShell after a successful provider step (`catalog/provider.go`, `post_script_windows.go`). Host must stage scripts (and `post_copy` files) to the guest scripts dir before apply.
- **Host wiring:** `guest_convergence.py` enriches plans with `post_script_guest` and copies staged files at apply time; agent tasks are used when `FENPOD_AGENT_USE_TASKS=1`. PS fallback remains for task failures when `FENPOD_AGENT_TASKS_FALLBACK=1`.
- **Remaining gap:** Agent validates `post_argv` / `post_copy` shape and verifies staged files exist; it does not copy from host at runtime (host staging via provisioning ISO / `guest_copy_to` is required).

### `fenpod.software-inventory` vs `Get-GuestSoftwareInventory.ps1`

- **PS behavior:** Full JSON document — Fenpod catalog install records, registry uninstall keys, optional AppX/features/winget/choco lists, plan correlation (`Get-GuestSoftwareInventory.ps1`).
- **Agent behavior:** Returns the same v1 JSON shape via `internal/inventory` (`fenpod.software-inventory` task).
- **Host wiring:** `guest_software_inventory.py` prefers the agent `fenpod.software-inventory` task when tasks are enabled; may fall back to PS only if `FENPOD_AGENT_TASKS_FALLBACK=1`.
- **Remaining gap:** Optional Windows features and AppX lists are best-effort (may be empty on agent path). Close via §18.2 evidence, not by restoring WinRM.

---

## §18.2 validation checklist (QEMU from scratch)

**Purpose now:** prove the shipped agent path end-to-end and unlock **PowerShell orchestration deletion** (§18.3). WinRM/`pywinrm` are already removed — this gate is **not** a WinRM-vs-agent decision redo.

Do **not** remove guest orchestration `.ps1` until **every** row passes on a **QEMU scratch install** with structured tasks enabled (fallback off for a strict run).

```mermaid
flowchart TB
  START["e2e-qemu-local.sh<br/>from-scratch apply-guest"]
  G1["G1-G5 ISO bootstrap NAT UI"]
  G2["G6-G9 files artifacts progress jobs"]
  G3["G10-G12 tasks catalog provision check"]
  G4["G13-G14 handoff failure UX"]
  PASS["Gate signed - section 18.3 PS deletion eligible"]
  FAIL["Fix + re-run Tier 3"]

  START --> G1 --> G2 --> G3 --> G4
  G4 -->|all pass| PASS
  G1 -->|any fail| FAIL
  G2 -->|any fail| FAIL
  G3 -->|any fail| FAIL
  G4 -->|any fail| FAIL
  FAIL --> START
```

**Command:**

```bash
FENPOD_AGENT_USE_TASKS=1 \
FENPOD_AGENT_TASKS_FALLBACK=0 \
./scripts/e2e-agent-qemu-local.sh --from-scratch --apply-guest
```

Equivalent: `fenpod project up --project projects/test --from-scratch --apply-guest` with `runtime.hypervisor: qemu`. Record automated subset via `./scripts/agent-gate-checklist.sh`.

| # | Check | How to verify |
|---|--------|----------------|
| G1 | Agent artifacts on provisioning ISO | ISO listing includes `fenpod-agent.exe`, `config.json`, `token.txt` |
| G2 | Stage copy (specialize) | `C:\Provisioning\fenpod\fenpod-agent.exe` exists before SetupComplete |
| G3 | Bootstrap as SYSTEM | `fenpod-agent bootstrap --install-service` completes; Windows service **Running** |
| G4 | NAT + health | Host `GET http://127.0.0.1:18080/v1/health` returns 200; authenticated `/v1/info` works |
| G5 | Debug UI | Browser `http://127.0.0.1:18080/ui/` loads (token); dashboard shows service + privilege |
| G6 | File API | Host `PUT` + `GET` a test file via agent API |
| G7 | Artifact HTTP | Guest agent fetches from `http://10.0.2.2:18765/harness/…` |
| G8 | Progress | Agent POSTs `ProgressEvent` JSONL; host TUI/progress bar updates |
| G9 | Async job | Catalog-plan (or other structured task) returns `jobId`; `GET /v1/jobs/{id}` completes; `/ui/jobs/{id}` 200. Raw `POST /v1/jobs` is disabled (`RawExecEnabled=false`) |
| G10 | Structured task | At least one task works (e.g. `windows.registry-set` or `windows.install-exe`) |
| G11 | Catalog plan | `POST /v1/tasks/fenpod.catalog-plan` installs ≥1 package **without** `Apply-CatalogPackage.ps1` on the hot path |
| G12 | Ready markers | `ready.json` + `fenpod.guest-provision-check` equivalent to `Check-GuestProvision.ps1` |
| G13 | Install handoff | `automate` wait succeeds with **agent health** (`/v1/health` + ready) |
| G14 | Failure UX | Induced failure prints `/ui/` URL and guest log tail in `failure_report` |

**While the gate is open:** agent-only `project up` / CI offline suites must stay green; keep PS scripts in-tree for ISO/recovery; do not delete them yet.

Record gate evidence (`/v1/info` JSON, job ids, `/ui/provision` snapshot, `.cache/fenpod/agent-gate-evidence/gate-*.json`) when signing §18.2. See design spec §18.3 for PS deletion steps **after** the gate — not before.

---

## Python orchestrator wiring (historical)

> The Python host was removed on 2026-11-17. The table below documents the former module layout; the Go equivalents live under `packages/fenpod/internal/` (`agent/`, `executor/guest/`, `qemu/`, `env/`, `automate/`) and are tested by `./scripts/run-tests.sh --go-host`.

| Module | Role |
|--------|------|
| `drivers/factory.py` | Always returns `AgentGuestExecBackend` (`FENPOD_GUEST_EXEC` ignored) |
| `drivers/guest/agent_backend.py` | Agent guest exec: ping, copy, read, task dispatch |
| `drivers/guest/agent_client.py` | HTTP client: `/v1/health`, `/v1/info`, `/v1/tasks/{type}`, job poll |
| `drivers/guest/agent_tasks.py` | `agent_tasks_enabled()`, task helpers, optional PS fallback logging |
| `drivers/guest/readiness.py` | `wait_for_guest_automation_ready()` — agent health/info |
| `drivers/guest/guest_provision_verify.py` | `run_guest_provision_check_task()` with optional PS fallback |
| `drivers/guest/guest_service.py` | Service list/status/start/stop via agent tasks |
| `executor/guest_convergence.py` | Catalog plan/package/url-catalog agent paths; post_script staging; optional PS fallback |
| `drivers/qemu/install_handoff_probe.py` | Install handoff readiness via agent |
| `agent_artifacts.py` / `agent_token.py` | Provisioning ISO agent binary + token |
| `fenpod_env.py` | `agent_use_tasks()`, `agent_tasks_fallback_enabled()` |
| `automate.py` | Guest wait uses `readiness.wait_for_guest_automation_ready()` |

**Tests:** `tests/test_agent_client.py`, `tests/test_agent_integration.py`, `tests/support/agent_harness.py`, `tests/support/stateful_agent_sim.py`, `tests/test_readiness.py`.

**Go tests:** `packages/fenpod-agent/internal/tasks/handlers_test.go`, catalog/plan tests, handoff integration tests via `./scripts/run-tests.sh --go-agent`.

---

## API surface (host → agent)

```mermaid
flowchart LR
  HOST["Host CLI"]
  subgraph api ["fenpod-agent HTTP :8080"]
    HEALTH["GET /v1/health"]
    INFO["GET /v1/info"]
    READY["GET /v1/ready"]
    TASKS["POST /v1/tasks/taskType"]
    JOBS["GET /v1/jobs/jobId"]
    FILES["GET/PUT /v1/files/path"]
    UI["GET /ui/dashboard"]
  end

  HOST -->|Bearer token| HEALTH
  HOST --> INFO
  HOST --> READY
  HOST --> TASKS
  TASKS -->|async| JOBS
  HOST --> FILES
  HOST -.->|debug| UI
```

- `POST /v1/tasks/{taskType}` — structured task; sync result or async `jobId`
- `GET /v1/jobs/{id}` — poll async tasks (install-exe, catalog-plan, etc.)
- `GET /v1/ready`, `GET /v1/info` — readiness and setup phase
- `GET/PUT /v1/files/…` — host↔guest file transfer

Task payloads for catalog flows mirror JSON in `packages/fenpod-agent/internal/catalog/types.go`. See [packages/fenpod-agent/README.md](../../packages/fenpod-agent/README.md) for examples.

### Branch `feat/agent-replace-winrm-and-ps` (2026-06)

| Flow | Agent task | Host wiring |
|------|------------|-------------|
| Dev UAC | `windows.registry-import` | `run_guest_dev_uac_policy` |
| Guest logs tail | file GET `/v1/files/…` | `guest_logs.py` |
| Guest script catalog | `fenpod.guest-script` | `_try_run_guest_script_via_agent` |
| Service install/uninstall | `windows.service-install` / `windows.service-uninstall` | `guest_service.py` |
| Software inventory | `fenpod.software-inventory` | fail-closed when `FENPOD_AGENT_TASKS_FALLBACK=0` |

Live G1–G14 and QEMU scratch (`e2e-agent-qemu-local.sh --strict --from-scratch --apply-guest`) are signed 2026-10-06. §18.3 PowerShell orchestration deletion is **done**; post-cutover gate `gate-20261006T095914Z.json`.
