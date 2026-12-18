# Host orchestrator migration: Python → Go

> **Status: complete — the Python host was removed on 2026-11-17** (commit `e4bd6dc`, "remove the Python orchestrator").
> `packages/fenpod-orchestrator`, the PyPI distributions (`fenpod`, `sumex-ref-env`, `tardoc-engine`),
> `requirements*.txt`, `pytest.ini`, `.python-version`, and all repo Python scripts are gone. `FENPOD_HOST_IMPL=python`
> is rejected everywhere; the only host CLI is the Go `fenpod` (`./scripts/build-fenpod.sh` → `bin/fenpod`, dispatched
> by `./scripts/fenpod`; release binaries via `./scripts/release-edition.sh community|pro` → `dist/fenpod-host/`).
>
> | Was (Python) | Now (Go) |
> |--------------|----------|
> | pipx / PyPI `fenpod`, `install.sh --python/--pypi/--venv-only` | `./install.sh` (Go build or GitHub Release binary); `packaging/homebrew/fenpod-go.rb` |
> | `fenpod test-host`, TARDOC pytest | `fenpod tardoc-validate` (Pro) |
> | `sumex-staging-manifest` | `fenpod sumex-staging write\|verify` (Pro) |
> | Playwright Chromium helper (`image install-browser`) | chromedp drives a local Chrome/Chromium; `fenpod image install-browser` only reports it |
> | Python helper scripts (JSON, PowerShell validation, ISO pick/research/analyze, catalog signing, agent gate, UI bridge) | `fenpod json get\|exists`, `fenpod validate-powershell`, `fenpod image pick-iso\|research-releases\|analyze-iso-drop`, `fenpod catalog sign\|refresh-publish`, `fenpod agent-gate-checklist`, `fenpod guest-agent ui-bridge` |
> | `host-pytest` deploy steps | `host-check` (declarative TOML) / `host-script` |
> | pytest suites, `scripts/host-parity.sh` | `./scripts/run-tests.sh` (Go only), `scripts/host-contract.sh`; live: `./scripts/e2e-qemu-local.sh` (Tier 2 via Go CLI, `--skip-vm`) |
> | `packages/fenpod-orchestrator/windows-vm/`, `QEMU.md`, `DUAL_BACKEND.md` | `packages/windows-vm/`, [docs/qemu.md](../qemu.md), [dual-backend-history.md](dual-backend-history.md) |
>
> The rest of this document is the historical migration plan. Paths and commands a reader would run have been updated (e.g. `host-parity.sh` → `host-contract.sh`, `QEMU.md` → `docs/qemu.md`); Python file/module references describe the removed code. Current status summary: [python-host-deprecation.md](python-host-deprecation.md).

This document defines how to migrate **`packages/fenpod-orchestrator`** (Python, PyPI **`fenpod`**) to a Go host CLI while preserving behavior — including the hard-earned scars encoded in QEMU launch, install handoff, deployment hardening, and failure UX.

It is designed around **test-first, phase-gated delivery**. Nothing ships without an explicit gate.

**Related:**

- [agent-ps-migration.md](agent-ps-migration.md) — guest agent tasks vs PowerShell; §18.2 validation gate
- [fenpod-guest-automation-agent-design.md](fenpod-guest-automation-agent-design.md) — agent API contract
- [dual-backend-history.md](dual-backend-history.md) (formerly `DUAL_BACKEND.md`) — **deprecated**; host is agent-only (kept for NAT / dual-channel diagrams)
- [docs/qemu.md](../qemu.md) (formerly `QEMU.md`) — install handoff, from-scratch, Apple Silicon scars
- [e2e-local.md](../e2e-local.md) — tiered test strategy (reuse tiers 1–3)
- [ADR 0002 — CLI UX and declarative state](adr/0002-cli-ux-declarative-state.md) — `--format json`, project/state model
- [generic-projects.md](generic-projects.md) — declarative projects; workloads stay out of core CLI
- [external-inspiration.md](external-inspiration.md) / [AGENTS.md](../../AGENTS.md) — UTM/Quickemu boundaries

## Reality check (2026-10)

Snapshot after the agent-replace-WinRM work and subsequent hardenings. Use this as the baseline for migration planning — **not** older dual-backend narratives.

| Area | Current reality |
|------|-----------------|
| **Python host** | ~53k LOC, **237** modules under `src/fenpod_orchestrator/`; **173** `test_*.py` modules (~18k LOC tests) |
| **Guest PS harness** | Specialize copy + recipes + project scripts remain; orchestration `.ps1` removed in §18.3 |
| **Go guest agent** | `packages/fenpod-agent` (~260 `.go` files); tasks default **on**; tray + native providers mature |
| **Guest exec** | **Agent-only.** `drivers/factory.py` always returns agent; `FENPOD_GUEST_EXEC` is **ignored** |
| **`FENPOD_AGENT_USE_TASKS`** | Defaults **True** (`fenpod_env.agent_use_tasks`) |
| **`FENPOD_AGENT_TASKS_FALLBACK`** | Always **False** after §18.3 (`agent_tasks_fallback_enabled`) |
| **WinRM** | Removed from host (`pywinrm` gone). Do **not** plan a Go WinRM MVP |
| **`fenpod-core` / `packages/fenpod`** | Phase 1: env, paths, catalog resolve, state schema, project validate |
| **§18.2 live gate** | **Signed** 2026-10-06 (scratch + G1–G14); **§18.3** orchestration PS deleted the same day |
| **Largest risk surface** | Install handoff + visual phase classifier + `scratch_reliability/` (not “just launch argv”) |

```mermaid
flowchart TB
  subgraph today ["Today"]
    PY["fenpod-orchestrator<br/>(Python CLI)"]
    AG["fenpod-agent<br/>(Go guest)"]
    PS["PowerShell harness<br/>(legacy until section 18.2)"]
    QEMU["QEMU / xorriso<br/>(external tools)"]
    ART["Artifact HTTP<br/>:18765"]

    PY --> QEMU
    PY -->|agent-only| AG
    PY --> ART
    AG --> ART
    AG -.->|fallback opt-in| PS
  end

  subgraph targetState ["Target"]
    GO["fenpod<br/>(Go host CLI)"]
    CORE["fenpod-core<br/>(shared types)"]
    AG2["fenpod-agent"]
    PS2["PS harness<br/>until section 18.2"]
    QEMU2["QEMU / xorriso"]
    ART2["Artifact HTTP"]

    GO --> CORE
    AG2 --> CORE
    GO --> QEMU2
    GO -->|agent-first| AG2
    GO --> ART2
    AG2 --> ART2
    AG2 -.-> PS2
  end

  today -.->|strangler migration| targetState
```

```mermaid
flowchart LR
  subgraph stays_py ["Stays Python"]
    TARDOC["tardoc-engine"]
    SUMEX["sumex-ref-env"]
  end

  subgraph becomes_go ["Becomes Go"]
    HOST["Host CLI"]
    GUEST["Guest agent"]
    SHARED["fenpod-core"]
  end

  subgraph external ["External either way"]
    TOOLS["QEMU · xorriso · ISO"]
  end

  HOST --> SHARED
  GUEST --> SHARED
  HOST --> TOOLS
  HOST --> GUEST
```

---

## Status

| Field | Value |
|-------|-------|
| **Status** | Phase 6 **live G3.6 proven** 2026-10-09 (Go from-scratch e2e + Tier 2). See [python-host-deprecation.md](python-host-deprecation.md). Intentional Python: Sumex/TARDOC, Playwright helper, `test-host`. |
| **Target** | Single Go `fenpod` binary for macOS/Linux host; shared module with `fenpod-agent` |
| **Default guest path** | Agent HTTP only (already true in Python) |
| **TUI** | New Bubble Tea UX — **not** a Rich port |
| **WinRM in Go** | **Out of scope** (cancelled former Phase 7) |

---

## Goals

1. **One implementation language** for host CLI and guest agent (Go), with shared protocol types.
2. **Simpler distribution** — static binary per GOOS/GOARCH; no Python 3.12 / pipx / venv for the orchestrator.
3. **Behavior parity** — every migrated surface guarded by existing or ported tests; Tier 3 QEMU e2e remains the final gate.
4. **Preserve hard-earned lessons** — fail-closed hardening, dual HTTP channels, install handoff policy, observability UX (see below).
5. **Fresh terminal UX** — [Charm Bubble Tea](https://github.com/charmbracelet/bubbletea) + lipgloss + bubbles for `automate`, `project up`, progress, and failure panels.
6. **Scriptability preserved** — ADR 0002: every user-facing command keeps `--format json` (or JSON-on-stdout) for CI and automation.

## Non-goals

- Rewriting **`packages/tardoc-engine`** or **`packages/sumex-ref-env`** (stay Python).
- Removing PowerShell harness scripts before [agent §18.2 gate](agent-ps-migration.md#182-validation-checklist-qemu-from-scratch) passes.
- Bundling QEMU, xorriso, or Windows ISOs inside the Go binary.
- Reintroducing WinRM / pywinrm-equivalent as a host backend.
- Feature freeze on Python orchestrator for the entire migration — use strangler pattern; Python stays default until Go passes gates per phase.
- Porting Rich TUI pixel-for-pixel; JSON/plain paths are the CI contract.

---

## Hard-earned lessons (must preserve)

These are product scars, not style preferences. A Go rewrite that “works on happy path” but drops any P0 item is a regression. Encoded in code/docs/tests today — **port the tests that enforce them**.

### P0 — Lose these and the product silently breaks

| # | Lesson | Where encoded today | Go risk if lost |
|---|--------|---------------------|-----------------|
| L1 | **Fail closed by default.** Partial success is failure. Overrides are explicit (`FENPOD_SETUPCOMPLETE_WARN_ONLY`, `FENPOD_PROVISIONING_ALLOW_PARTIAL`, `FENPOD_APPLY_HEALTH_GATE_WARN_ONLY`). | `.cursor/rules/observability-first-automation.mdc`, `deployment_hardening.py`, `scratch_reliability/apply_health_gate.py` | “Green” half-provisioned VMs |
| L2 | **Failure UX spine:** flush deferred UI → headline → **every** error line → persistent log paths → guest log tails / `/ui/` / `fenpod diagnose`. | `failure_report.py`, `ui_log.flush_deferred`, `drivers/guest/feedback.py` | Undebuggable Tier 3 |
| L3 | **Dual HTTP channels are permanent:** Artifact HTTP `:18765` (bulk + progress ingest) **and** Agent HTTP `:18080→8080` (control plane). Agent is not a file CDN. | Agent design §4, `artifact_server.py`, NAT ports | Broken catalog fetch / progress / handoff |
| L4 | **Install handoff is a policy state machine**, not “eject ISO.” Soft QMP eject when guest alive; hard disk-only relaunch as fallback. ARM warm reboot: QMP RESET without SHUTDOWN → **defer**, never stop QEMU. `handoff-safe` push is **informational only** — must not authorize SIGTERM. | `drivers/qemu/install_handoff_*.py`, `install_phase*.py`, `QEMU.md` | Black screens, boot loops, “unexpected restart” |
| L5 | **Guest exec is agent-only.** Do not reintroduce WinRM as MVP. Tasks on by default; PS fallback off by default. | `drivers/factory.py`, `fenpod_env.py` | Months of dead-end backend work |
| L6 | **SetupComplete gate before catalog apply.** Log must end with `fenpod-setupcomplete ok` (prefer `ready.json` too). Existing disks never re-run SetupComplete — recreate / `--from-scratch`. | `deployment_hardening.verify_guest_setupcomplete`, `apply_health_gate.py` | Apply onto half-bootstrapped guests |
| L7 | **Tests as behavioral spec; Tier 3 is the release gate.** Offline CI never replaces QEMU scratch. Assert error substrings and argv goldens, not “looks right.” | This doc, `e2e-local.md`, `scripts/e2e-qemu-local.sh` | Silent argv/NAT/schema drift |

### P1 — Product identity and contracts

| # | Lesson | Where encoded |
|---|--------|---------------|
| L8 | **Automation before configuration.** Env vars are overrides; discover tools; fail with what was tried. | observability rule, `host_probe/`, `launch.py` |
| L9 | **Declarative projects are the product.** Workloads (Sumex/TARDOC) stay in `projects/` / example packages — not hardcoded into host CLI. | `generic-projects.md`, ADR 0002 |
| L10 | **ADR 0002 CLI contracts:** `--format json`, state schema, env taxonomy, `FENPOD_PLAIN` / `NO_COLOR`. | ADR 0002 |
| L11 | **Catalog trust:** Ed25519 signatures, trusted keys, resumable `.partial` downloads. | `catalog/`, `security/trust`, `share/signing/` |
| L12 | Prefer **idempotent destroy + `--from-scratch`** over partial manual repair; purge stale ISO fingerprints after unattend/script fixes. | `QEMU.md`, `qemu-from-scratch.sh` |
| L13 | When automate **skips create-vm**, run **deployment health audit** (stale provisioning ISO, ping, Check-GuestProvision, pending apply). | `audit_existing_vm_deployment` |
| L14 | **Validate provisioning ISO staging before mkiso** (`SetupComplete.cmd`, agent exe, UAC reg, catalog plans). | `validate_provisioning_staging` |
| L15 | **Probe plans:** domain YAML on host (`probes/`); generic primitives in agent (`fenpod.probe-plan`). | `agent-ps-migration.md`, `probes/` |

### P1 — Guest / host integration

| # | Lesson | Where encoded |
|---|--------|---------------|
| L16 | Do not delete PS until **§18.2** is signed (even though host is already agent-only). | `AGENTS.md`, agent-ps §18.2–18.3 |
| L17 | **`post_script` / `guest_script` staging:** host stages to `C:\ProgramData\fenpod\scripts\`; agent does not pull arbitrary host paths. | `guest_convergence.py`, generic-projects |
| L18 | **NAT port matrix is sacred** (agent 18080→8080, RDP 3389, artifact 18765, project `[network]`). | `nat_ports.py`, launch goldens |
| L19 | **Display today: `ramfb` + RDP**, not SPICE. UTM inspires future display work; automate must not depend on cocoa/SPICE. | `AGENTS.md`, `launch.py` |
| L20 | **Guest agent hot upgrade** without scratch reinstall (stage → `fenpod.agent-upgrade` → restart → poll `/v1/ready`). | `QEMU.md`, upgrade scripts |
| L21 | Failure UX must surface agent **`/ui/`** + diagnose bundle (G14). | agent-ps G14, `diagnose_bundle.py` |

### P2 — Operational scars (easy to under-port)

| # | Lesson | Where encoded |
|---|--------|---------------|
| L22 | **QEMU launch scars:** Hyper-V enlightenments on KVM (avoids Setup “83%” livelock); RTC `base=localtime`; prefer 4MiB OVMF on Ubuntu 24.04+; ARM `virt` + `ramfb` + USB input; dual QMP sockets; force one socket for Windows client vCPU topology; macOS mounted ISO → empty UEFI map (`iso_host.py`). | `launch.py`, `iso_host.py`, recent KVM enlightenment fix |
| L23 | **Install stall detector:** disk not growing while agent unreachable ⇒ Setup hung — don’t burn the full wait budget (`FENPOD_INSTALL_STALL_SEC`, default 900s). | `automate.py` |
| L24 | Guest scripts: **ASCII-only**, BOM care, unattend path ≤259 chars; short RunSynchronous stubs (never inline EncodedCommand); EFI ~260MB. | `.cursor/rules/powershell-scripts.mdc`, `QEMU.md` |
| L25 | ISO repack stays **subprocess** (xorriso/hdiutil); fingerprint cache carefully; prune superseded repacks. | `repack_install_iso.py` |
| L26 | Log resolved discovery paths on **success** (template, provisioning ISO, VM name, catalog plan) into `ui.log`. | observability rule |
| L27 | **Error-message regression tests** are first-class (assert substrings). | `test_failure_report.py`, etc. |
| L28 | **`scratch_reliability/`** is not optional: apply health gate, checkpoints/resume, adaptive timeouts, from-scratch doctor, diagnose bundles. | `scratch_reliability/` |
| L29 | Step timing / ETA history under `.cache/fenpod/automate-step-durations.json`. | `automate_step_timing.py` |
| L30 | Apple Silicon + **image-manifest** discipline (Win11 ARM64 vs wrong ISO). | `RISK_REGISTER.md`, image-manifest |
| L31 | Agent binary: `CGO_ENABLED=0`, LocalSystem, token-gated `/ui`, listen `0.0.0.0:8080` + firewall. | agent README / design |
| L32 | External inspiration boundaries: UTM for future SPICE; Quickemu for argv patterns — **not** Win11 ARM64 product template. | `AGENTS.md` |
| L33 | **Install boot order is disk 1, media 2 — never media first.** The repacked ISO uses `efisys_noprompt.bin`, so media-first restarts Setup on every Windows reboot (reinstall loop, observed 2026-10-19). An empty disk has no boot entry; EDK2 falls through to the media. | Go `qemu/launch.go` `BuildQEMUArgv` |
| L34 | **Install handoff (Go replacement for the Python detached QMP watcher):** install QEMU runs with `-action reboot=shutdown,shutdown=pause`, so every Windows reboot freezes the VM. wait-guest resumes it: below `FENPOD_QEMU_INSTALL_EJECT_GIB` (4) it reboots unchanged; at/above it `qom-set bootindex=-1` on `fenpod-install-cd` (media stays readable — specialize/first logon stage `C:\Provisioning` from it), writes `.fenpod-install-boot-handoff`, restores `reboot=reset`. QEMU rebuilds fw_cfg `bootorder` on reset and EDK2 drops unlisted PciRoot boot options (verified with real EDK2: USB no longer tried). No event race; if the CLI dies the VM stays paused until the next automate. `FENPOD_QEMU_INSTALL_HANDOFF=0` disables. | Go `qemu/install_reboot.go`, `automate/wait_guest.go` |
| L35 | **Never `device_del` install media at the first Windows reboot**: specialize runs `fenpod-stage.cmd` from the install USB after that reboot. Python re-attached provisioning (`setup_continue`); Go keeps the media non-bootable, and `BuildQEMUBootArgv` re-attaches it without bootindex on ARM until `guest-installed.marker`. | `unattend/hooks.go`, Go `qemu/launch.go` |
| L36 | **Firmware serial log** `<vmDir>/firmware-serial.log` (`BdsDxe: loading/failed to load Boot000N …`) explains "Start boot option" stalls; its tail is appended to UEFI/install-stall/timeout errors. | Go `qemu/firmware_serial.go` |
| L37 | **Fail closed after a failed wait-guest:** when the agent was never reachable, screenshot + stop the VM (`FENPOD_KEEP_FAILED_VM=1` keeps it). A VM spinning on TianoCore overnight wastes the host and hides the failure. | Go `automate/plan.go` |
| L38 | **Post-SetupComplete reboot recovery:** blank console + no agent was fixed by stop/start, not waiting. After `FENPOD_POST_SETUPCOMPLETE_REBOOT_RECOVER_SEC` (600s; 0 disables) cold-restart once unless the screen shows Windows installing/specializing. | Go `executor/apply/post_setupcomplete_reboot.go` |

```mermaid
flowchart TB
  L["Lessons to preserve"]
  L --> P0["P0 fail-closed · failure UX · dual HTTP · handoff · agent-only · SetupComplete · Tier 3"]
  L --> P1["P1 contracts · projects · trust · NAT · probes · PS until 18.2"]
  L --> P2["P2 launch scars · stall detect · scratch_reliability · ASCII/ISO"]
```

---

## Prerequisites (do first)

Complete or advance these **before** Phase 2 (live VM / handoff work):

```mermaid
flowchart TD
  P1["P1: section 18.2 agent gate<br/>live evidence or clear deferral"]
  P2["P2: Extract fenpod-core<br/>(shared protocol types)"]
  P3["P3: JSON CLI contracts<br/>(ADR 0002 black-box spec)"]
  PH2["Phase 2+<br/>(QEMU + handoff + live VM)"]

  P2 --> PH2
  P3 --> PH2
  P1 --> PH2
```

| # | Prerequisite | Why |
|---|---|---|
| P1 | [§18.2 agent validation gate](agent-ps-migration.md#182-validation-checklist-qemu-from-scratch) | Evidence for PS deletion (§18.3); Go host assumes agent-only. **Signed 2026-10-06** |
| P2 | Extract **`packages/fenpod-core`** | Catalog, progress, taskpolicy, handoff JSON — **in progress** |
| P3 | Document **JSON CLI contracts** | ADR 0002 commands with `--format json` become the black-box spec for Go |

Recommended live validation (agent path; no `FENPOD_GUEST_EXEC` needed):

```bash
export FENPOD_AGENT_USE_TASKS=1
./scripts/e2e-qemu-local.sh --from-scratch --apply-guest
# or: ./scripts/e2e-agent-qemu-local.sh
```

---

## Target repository layout

```mermaid
flowchart TB
  subgraph packages ["packages/"]
    CORE["fenpod-core<br/>catalog · progress · taskpolicy · handoff"]
    HOST["fenpod<br/>cmd/fenpod + internal"]
    AGENT["fenpod-agent<br/>(existing guest)"]
  end

  subgraph host_internal ["fenpod/internal"]
    CLI["cli/"]
    QEMU["qemu/ + handoff/"]
    PROV["provision/"]
    ART["artifact/"]
    AGC["agent/"]
    CAT["catalog/"]
    PROJ["project/"]
    STATE["state/"]
    EXEC["executor/"]
    HARD["hardening/"]
    SCRATCH["scratch/"]
    TUI["tui/ Bubble Tea"]
  end

  HOST --> CORE
  AGENT --> CORE
  CLI --> QEMU
  CLI --> PROV
  CLI --> ART
  CLI --> AGC
  CLI --> EXEC
  CLI --> HARD
  CLI --> SCRATCH
  CLI --> TUI
```

```text
packages/
  fenpod-core/           # NEW — shared types, catalog plan v1, progress, taskpolicy
  fenpod/                # NEW — host CLI (cmd/fenpod)
    cmd/fenpod/
    internal/
      cli/               # Cobra commands (mirror current click groups)
      qemu/              # launch, spawn, QMP, repack (subprocess to xorriso/hdiutil)
      qemu/handoff/      # install handoff policy, phase classifier, stall detector
      provision/         # provisioning ISO build + staging validation
      artifact/          # artifact HTTP server (guest 10.0.2.2:18765)
      agent/             # agent HTTP client (port of agent_client.py)
      catalog/           # resolve, fetch, trust (uses fenpod-core)
      project/           # fenpod.toml, state YAML
      state/             # JSON Schema validation
      executor/          # guest/host convergence
      hardening/         # SetupComplete gate, existing-VM audit
      scratch/           # apply health gate, checkpoints, doctor, diagnose
      probes/            # host-side probe plan YAML loaders
      tui/               # Bubble Tea models (automate, project up, doctor)
  fenpod-agent/          # existing — depends on fenpod-core
```

**Distribution:** GitHub Releases (`fenpod-darwin-arm64`, `linux-amd64`, …), Homebrew formula, optional `go install …`. PyPI **`fenpod`** deprecated after Phase 6.

---

## Suggested port order (operational, not just phase table)

1. **Contracts:** JSON CLI, state schema, catalog trust, NAT argv goldens  
2. **Artifact server + progress schema + agent client** (dual channel)  
3. **QEMU launch argv + install handoff policy + phase classifier + stall detector** (largest risk)  
4. **Provisioning ISO staging validation + agent bake-in**  
5. **Guest convergence + SetupComplete/ready gates + failure_report**  
6. **`scratch_reliability` / diagnose / audit-existing-VM**  
7. **Bubble Tea** (after JSON paths green)  
8. **PS deletion only after §18.2 evidence** (independent of host language)

---

## Test strategy (core of this migration)

The Python tree has **~173 test modules** and a dense unit surface (~18k LOC). Treat them as a **behavioral specification**, not throwaway code.

### Principle: tests lead, implementation follows

```mermaid
flowchart LR
  A["1. Identify<br/>Python tests"] --> B["2. Port / wrap<br/>Go tests"]
  B --> C["3. Implement<br/>Go code"]
  C --> D["4. Tier 1 CI<br/>every PR"]
  D --> E{"Phase gate<br/>passed?"}
  E -->|no| C
  E -->|yes| F["Tier 2/3<br/>local sign-off"]
```

For each phase:

1. **Identify** the Python tests that cover the phase scope.
2. **Port or wrap** those tests for Go (same inputs, same assertions).
3. **Implement** Go until green.
4. **Run Tier 1** in CI on every PR; **Tier 2/3** locally before phase sign-off.

Never mark a phase complete on “looks right” — only on **explicit gate tables** below.

### Four test layers

```mermaid
flowchart TB
  L4["Layer 4 - Tier 3 QEMU lifecycle<br/>scripts/e2e-qemu-local.sh<br/>Manual before release"]
  L3["Layer 3 - Tier 2 live VM<br/>FENPOD_E2E / FENPOD_E2E_QEMU<br/>Manual / nightly"]
  L2["Layer 2 - Go integration<br/>agent harness + artifact HTTP<br/>Every PR"]
  L1["Layer 1 - Offline unit + contract<br/>go test + pytest<br/>Every PR"]

  L4 --> L3 --> L2 --> L1
```

| Layer | Env / runner | Scope | CI |
|-------|--------------|-------|-----|
| **L1 Offline unit** | `go test ./...`, `pytest` (no e2e markers) | Pure logic, argv builders, golden files, hardening messages | Every PR |
| **L2 Integration** | Go `testing` + subprocess agent | Real `fenpod-agent` + artifact server (port of `tests/support/agent_harness.py`) | Every PR |
| **L3 Tier 2 e2e** | `FENPOD_E2E_QEMU=1` | Agent ping, validator ports on running VM | Manual / nightly |
| **L4 Tier 3 lifecycle** | `./scripts/e2e-qemu-local.sh` | create-vm → install → provision → apply-guest | Manual before release |

Reuse [e2e-local.md](../e2e-local.md) tiers verbatim; extend scripts to invoke Go via `FENPOD_HOST_IMPL=go` during dual-run.

### Contract tests (golden files)

Add `packages/fenpod/testdata/contracts/` (mirror critical fixtures from Python `tests/fixtures/`):

| Contract | Python source tests | Golden artifact | Go assertion |
|----------|---------------------|-----------------|--------------|
| QEMU launch argv (darwin arm64) | `test_qemu_launch_darwin.py` | `testdata/qemu/launch-darwin-arm64.json` | Deep-equal argv slice |
| QEMU launch argv (linux kvm) | `test_qemu_launch_linux.py` | `testdata/qemu/launch-linux-amd64.json` | Same (+ `hv_*` flags) |
| NAT port forwards | `test_nat_ports.py` | `testdata/network/nat-rules.json` | Rule names + host/guest ports |
| Catalog plan v1 validation | `test_guest_convergence.py`, agent `plan_test.go` | `testdata/catalog/plan-*.json` | Valid/invalid + error substring |
| State v1 JSON Schema | `test_state_validate.py` | `share/schema/state-v1.schema.json` + `testdata/state/*.yaml` | Schema pass/fail |
| Progress event JSONL | `test_progress_channel.py` | `testdata/progress/event-*.jsonl` | Parse + required fields |
| Agent task request bodies | `test_agent_client.py` | `testdata/agent/tasks/*.json` | HTTP body match |
| Provisioning ISO file list | `test_build_provisioning_iso.py` | `testdata/provision/iso-manifest.txt` | Sorted relative paths |
| Install handoff policy | `test_install_handoff_*.py`, phase templates | `testdata/handoff/*.json` | Soft/hard eject, RESET deferral, handoff-safe non-trigger |
| Failure report shape | `test_failure_report.py` | `testdata/failure/*.txt` | Substring: headline, log paths, next step |

**Workflow:** When Python tests change behavior intentionally, update golden files in the **same PR**.

### Python tests → Go porting map

Maintain `docs/architecture/host-python-to-go-test-map.md` (not created yet) with:

`python_test_file | go_test_file | status: pending|ported|wrapped|retired`

Priority order (highest signal / lowest flake):

1. CLI smoke / help / `--format json`
2. QEMU argv / spawn / **install handoff + phase + stall**
3. Catalog / trust / signed catalog
4. Agent client + task bodies
5. Artifact server + progress channel
6. Guest convergence (unit/mocked)
7. Provisioning ISO staging validation
8. Deployment hardening + apply health gate
9. `scratch_reliability` / diagnose / existing-VM audit
10. Project / state

**Do not port initially:** Rich-specific tests (`test_tui.py`, `test_guest_stream_ui.py`, …) — replace with Bubble Tea model tests + JSON path contracts.

### Dual-run harness (transitional)

```bash
# Python fallback removed 2026-11-17; the parity harness became a Go-only contract check:
./scripts/host-contract.sh --phase N
```

`scripts/host-parity.sh` (to build):

1. Run shared contract fixtures against Python `fenpod`.
2. Run same fixtures against Go `fenpod`.
3. Diff JSON stdout / exit codes / stderr headline patterns.

Parity failures block merge during Phases 2–5.

### Agent integration harness in Go

Port `packages/fenpod-orchestrator/tests/support/agent_harness.py` → `packages/fenpod/internal/test/agentharness/`:

- Build or reuse `fenpod-agent` test binary
- Start artifact HTTP on ephemeral port
- Start agent with test token + fake provisioning root
- Assert `/v1/ready`, handoff JSONL, progress POST

### Error-message regression tests

| Python test | Requirement |
|-------------|-------------|
| `test_failure_report.py` | Headline + error lines + log path hints |
| `test_automate_failure_report.py` | `automate` failure flushes deferred UI |
| `test_deployment_hardening.py` | SetupComplete gate, ISO staging abort |
| `test_guest_feedback.py` | Guest log tails on failure |

Go tests assert **substring presence** in stderr (root cause, next step, `.cache/fenpod/ui.log`, guest-diagnostics, `/ui/`).

### Bubble Tea TUI tests

TUI is **new UX**; gates are functional (steps complete, failures loud), not pixel parity with Rich.

| Technique | Use for |
|-----------|---------|
| Model unit tests | `tea.Model` Update/Init without terminal |
| Golden snapshots | Failure panel / step list where stable |
| JSON / plain path | `--format json` / `FENPOD_PLAIN=1` — CI primary |

---

## Phased migration plan

Indicative timeline (weeks are order-of-magnitude):

| Phase | Focus | Duration |
|-------|--------|----------|
| 0 | Shared core + test scaffolding | 2-4 weeks |
| 1 | Offline host surface (catalog, state, CLI, trust) | 4-6 weeks |
| 2 | QEMU + **install handoff** + provisioning ISO + artifact server | 8-12 weeks |
| 3 | Agent guest exec + convergence + hardening + scratch gates | 6-8 weeks |
| 4 | Bubble Tea UX + automate / project up | 4-6 weeks |
| 5 | Remaining CLI + host parity | 4-6 weeks |
| 6 | Deprecate Python orchestrator | 2-4 weeks |

Former **Phase 7 (Go WinRM)** is **cancelled** — host is already agent-only.

```mermaid
flowchart LR
  P0["P0 Core"] --> P1["P1 Offline"]
  P1 --> P2["P2 QEMU + handoff"]
  P2 --> P3["P3 Agent + harden"]
  P3 --> P4["P4 Bubble Tea"]
  P4 --> P5["P5 Full CLI"]
  P5 --> P6["P6 Retire Python"]
```

```mermaid
flowchart TB
  USER["fenpod command"] --> ROUTER{"FENPOD_HOST_IMPL"}
  ROUTER -->|python| PY["Python orchestrator"]
  ROUTER -->|go| GO["Go fenpod"]
```

During Phases 0–5, Python remained the default for pipx/`fenpod` on PATH. **Phase 6:** repo-local `./scripts/fenpod` and `scripts/e2e-qemu-local.sh` default to Go (`bin/fenpod`, auto-built when `go` is present). (The `FENPOD_HOST_IMPL=python` override existed until the Python host was removed on 2026-11-17; it is now rejected.)

### Phase 0 — Shared core + test scaffolding (2–4 weeks)

**Deliverables**

- `packages/fenpod-core` extracted from agent catalog/progress/taskpolicy/setup handoff types
- `packages/fenpod/cmd/fenpod` skeleton: `version`, `doctor --format json`
- `packages/fenpod/testdata/contracts/` seeded from Python fixtures
- `scripts/host-parity.sh` stub (version JSON only)
- CI job: `go test ./packages/fenpod-core/... ./packages/fenpod/...`

**Gate**

| Check | Command |
|-------|---------|
| G0.1 | Agent tests still pass after core extraction | `./scripts/run-tests.sh --go-agent` |
| G0.2 | Catalog plan validation identical Python vs Go on fixture set | `go test ./packages/fenpod-core/catalog/... -run Contract` |
| G0.3 | Progress event round-trip JSON | `go test ./packages/fenpod-core/progress/... -run Contract` |

---

### Phase 1 — Offline host surface (4–6 weeks)

**Scope:** No VM. Port L1 tests for paths, env, catalog resolve, state validate, trust, CLI help.

| Python module area | Go package |
|--------------------|------------|
| `paths.py`, `fenpod_env.py` | `internal/env`, `internal/paths` (G1.4 started) |
| `catalog/resolve.py`, `security/trust.py` | `internal/catalog`, `internal/trust` |
| `state/validate.py` | `internal/state` (+ jsonschema lib) |
| `project/load.py`, `fenpod.toml` | `internal/project` |
| Click groups: `catalog`, `image`, `trust`, `state` | `internal/cli/…` |

**Gate (Tier 1 — CI)**

```bash
./scripts/run-tests.sh --ci-mirror
go test ./packages/fenpod/... -count=1
./scripts/host-contract.sh --phase 1   # formerly host-parity.sh
```

| Check | Python test anchor |
|-------|-------------------|
| G1.1 | `test_cli_smoke.py` — `project validate` example dirs — **NAT + JSON validate landed** |
| G1.2 | `test_state_validate.py` — **landed** (schema, plan stub, catalog merge, runtime probe) |
| G1.3 | `test_catalog_resolve.py`, `test_trust.py` — **trust + resolve + remote fetch landed** (`catalog fetch` validates + verifies `.sig` when present / `--require-signature`) |
| G1.4 | `test_paths.py`, `test_fenpod_env.py` (incl. agent task defaults) — **landed** (`internal/paths`, `internal/env`) |
| G1.5 | `--format json` on catalog / plan-state / validate-state / project validate / catalog list / catalog fetch — **landed** |

---

### Phase 2 — QEMU + install handoff + provisioning + artifact server (8–12 weeks)

**Scope:** Hypervisor lifecycle and dual-channel host services. **Largest risk phase** — underestimating handoff repeats years of Apple Silicon pain.

```mermaid
sequenceDiagram
  participant CLI as fenpod CLI
  participant Q as QEMU subprocess
  participant ISO as xorriso / hdiutil
  participant ART as artifact HTTP
  participant GA as fenpod-agent.exe

  CLI->>ISO: repack install ISO
  CLI->>ISO: build provisioning ISO
  Note over ISO,GA: Stage agent + PS + catalog on ISO
  CLI->>Q: spawn VM + NAT forwards
  CLI->>ART: serve 10.0.2.2:18765
  Note over Q,GA: Guest boot + SetupComplete
  Note over CLI,Q: Install handoff policy + phase classifier
  GA->>ART: fetch harness / catalog artifacts
```

| Python module | Go package |
|---------------|------------|
| `drivers/qemu/launch.py`, `spawn.py`, `iso_host.py` | `internal/qemu/launch`, `spawn` |
| `drivers/qemu/install_handoff_*.py`, `install_phase*.py` | `internal/qemu/handoff` |
| `drivers/qemu/repack_install_iso.py` | `internal/qemu/repack` |
| `build_provisioning_iso.py`, `deployment_hardening.validate_provisioning_staging` | `internal/provision` |
| `drivers/guest/artifact_server.py` | `internal/artifact/server` |
| Install stall detector in `automate.py` | `internal/qemu/handoff` / automate wiring |

**Gate**

| Check | Command / test |
|-------|----------------|
| G2.1 | Launch argv contracts (darwin + linux, incl. `hv_*`) — **landed** (`internal/qemu`) |
| G2.2 | Handoff policy: soft/hard eject, RESET deferral, handoff-safe non-SIGTERM — **warm-defer policy landed** (`internal/qemu/handoff`) |
| G2.3 | Phase classifier templates — **landed** (`internal/qemu/phase`, `share/install-phase-templates/`) |
| G2.4 | Provisioning ISO layout + staging abort — **populate + validate + mkiso landed** (`internal/provision`) |
| G2.5 | Artifact HTTP health + progress/handoff ingest — **landed** (`internal/artifact`) |
| G2.6 | macOS mounted-ISO guard — **landed** (`internal/qemu` iso_host) |
| G2.7 | Agent harness (L2) — **landed** (`internal/agent` client + subprocess harness) |

**Tier 3 partial:** Go `create-vm` + `destroy-vm` on scratch VM (no catalog apply), plus one observed handoff to desktop/agent-ready.

---

### Phase 3 — Agent guest exec + convergence + hardening (6–8 weeks)

**Scope:** Port agent client + convergence + **fail-closed** gates. No WinRM.

```mermaid
flowchart LR
  HOST["Go host CLI"]
  NAT["NAT :18080 to :8080"]
  AGENT["fenpod-agent"]
  TASKS["POST /v1/tasks/..."]
  ART["Artifact :18765"]

  HOST -->|Bearer token| NAT
  NAT --> AGENT
  HOST --> TASKS
  TASKS --> AGENT
  HOST --> ART
  AGENT --> ART
```

| Python module | Go package |
|---------------|------------|
| `drivers/guest/agent_client.py`, `agent_tasks.py` | `internal/agent/…` |
| `executor/guest_convergence.py` | `internal/executor/guest` |
| `deployment_hardening.py` | `internal/hardening` |
| `scratch_reliability/*` | `internal/scratch` |
| `drivers/guest/feedback.py`, `failure_report.py` | `internal/hardening` / `internal/observability` |
| `probes/` + probe plan wiring | `internal/probes` |

**Gate**

| Check | Notes |
|-------|-------|
| G3.1 | `test_agent_client.py` — task POST bodies, poll, errors — **landed** (`internal/agent` PostTask/RunTask/WaitJob) |
| G3.2 | `test_guest_convergence.py` (unit/mocked) — plan build, post_script staging — **landed** (plan/sort/validate + post_script enrich/ISO copy + catalog-plan task client + log status) |
| G3.3 | `test_deployment_hardening.py` — SetupComplete fail-closed — **landed** (`internal/hardening` VerifyGuestSetupComplete + AuditExistingVM) |
| G3.4 | Apply health gate + existing-VM audit | `scratch_reliability` tests — **landed** (`internal/scratch` health gate + checkpoint/run-id; audit in `internal/hardening`) |
| G3.5 | Failure UX G14 — `/ui/` URL + guest log tail | `test_failure_report.py`, `test_guest_feedback.py` — **landed** (`internal/observability` FormatOperationFailure + AgentDebugUIURL + diagnostics persist) |
| G3.6 | §18.2 / Tier 3 with Go host — **live proven 2026-10-09** (`e2e-qemu-local.sh` defaults to Go; `FENPOD_E2E_ALLOW_DESTROY=1` + `--from-scratch --apply-guest`; Tier 2 pytest OK; go-host-smoke asserts contract) |

```bash
# Safe readiness (no wipe):
FENPOD_HOST_IMPL=go ./scripts/e2e-qemu-local.sh --preflight

# Live (DESTROYS ~/.fenpod/qemu/<vm>/):
export FENPOD_AGENT_USE_TASKS=1
FENPOD_HOST_IMPL=go FENPOD_E2E_ALLOW_DESTROY=1 \
  ./scripts/e2e-qemu-local.sh --from-scratch --apply-guest
```

---

### Phase 4 — Bubble Tea UX + `automate` / `project up` (4–6 weeks)

**Scope:** New TUI; wire into main workflows. JSON flags remain primary for CI.

**Libraries:** Charm Bubble Tea + lipgloss when CI Go ≥ 1.23; until then `internal/tui` is an Init/Update/View dashboard with ASCII output (`NO_COLOR` / `FENPOD_PLAIN` fail closed to plain). JSON remains the CI primary.

**Screens (minimum)**

| Screen | Replaces (Python) | Model tests |
|--------|-------------------|-------------|
| Step dashboard | `tui.py` automate Live | Step state machine |
| Failure panel | `failure_report.py` + Rich | Golden stderr + log paths |
| Progress ingest | guest progress channel | JSONL reader |
| Doctor / quickstart | `quickstart.py`, from-scratch doctor | Non-interactive JSON first |

**Gate**

| Check | Notes |
|-------|-------|
| G4.1 | `automate --format json` parity — **progressed** (`internal/automate` + `internal/qemu` Inspect/StartExistingVM/CreateAndLaunchVM/Spawn; boots existing disk or first-time create with `--windows-iso --install-iso-repacked`; waits `/v1/ready`; `--from-scratch` refused) |
| G4.2 | `project up --format json` (incl. `--vm-only` semantics) — **scaffold landed** (`internal/projectup` + `fenpod project up` / `project-up`) |
| G4.3 | Failure UX — flush deferred equivalent + G14 — **landed** (`internal/tui` failure panel on automate/project-up text failures) |
| G4.4 | `NO_COLOR` / `FENPOD_PLAIN=1` — **landed** (`env.PlainOutput` + ASCII dashboard, no ANSI under those flags) |
| G4.5 | Tier 3 full lifecycle with `FENPOD_PLAIN=1` — **deferred** (live VM) |

**Policy:** Replace Python host with Go wherever it makes sense. Stay Python only for: Sumex/TARDOC packages, optional Playwright Chromium helper, and `test-host` pytest runner.

**Also landed (Phase 4/5 — host CLI parity):** Go covers the Python host surface except intentional exceptions (`test-host` pytest, Sumex/TARDOC packages, optional Playwright Chromium helper). Includes: `apply`/`apply-state`, `cache` status/mirror/`--from-state` (guest_url_catalog + toolchain)/mirror-url-catalog/mirror-toolchain, `catalog` (+ APT-style sources merge via `LoadMergedCatalog`, source, update, validate-url-manifest), automate **host catalog/mirror prefetch** during guest wait, `image` (+ releases, check-update, repack), `install-phase` classify/capture-reference/suggest/record, `vm-screenshot`/`vm-input` (QMP), `guest-service`/`guest-install-state`/`guest-probe`/`guest-recipe`/`guest-tools`, `project` init/verify/up/state.

---

### Phase 5 — Remaining CLI + host parity (4–6 weeks) — **DONE**

**Scope:** Rich TUI menu UX polish; Playwright Chromium *install* still via Go shelling to Python (`image install-browser`).

**Gate**

| Check | Python anchor |
|-------|---------------|
| G5.1 | `test_cli_help_all_commands.py` — Go `help` + `host-parity.sh` list core cmds; full Python command matrix deferred |
| G5.2 | Image download — list/resolve/`resolve-index`/Range/prune + Autounattend **render+repack** + create-vm auto index + **microsoft_picker** + Eval Center fwlink + SHA scrape + Playwright bridge (`ms-iso-browser-resolve.py`) landed |
| G5.3 | Guest service / inventory / agent upgrade — landed |
| G5.4 | Offline suite — `scripts/go-host-smoke.sh` / `./scripts/run-tests.sh --go-host-smoke` |
| G5.5 | APT `LoadMergedCatalog` + `cache mirror --from-state` + automate host catalog/mirror prefetch — landed |

---

### Phase 6 — Deprecate Python orchestrator (2–4 weeks) — **G3.6 LIVE COMPLETE** (2026-10-09)

**Deliverables**

- Default release artifact: Go binary only — **scaffold:** `scripts/build-fenpod.sh`, `scripts/release-fenpod-host.sh` → `dist/fenpod-host/`, `packaging/install.sh --go`, `packaging/homebrew/fenpod-go.rb`
- PyPI **`fenpod`** deprecation notice — [python-host-deprecation.md](python-host-deprecation.md) + `pyproject.toml` description (removal still pending R2)
- Go `--from-scratch --confirm` + ISO ensure/repack; guest apply / automate wait-guest failures pull log tails → `.fenpod/guest-diagnostics/latest.log`; failures append `.cache/fenpod/ui.log`; guest apply records `guest-control.log` + `guest-runs.ndjsonl`; `apply --guest` runs `guest_script` / `guest_url_catalog` / `agent_task` / `agent_upgrade` via agent; `GUEST_URL_CATALOG_*` + `VM_HOSTNAME` env parity; create-vm `--attended` / `--retry-unattended` / `--no-system-provisioning` / `--with-post-install` (legacy post-install noted, not run); `doctor --from-scratch`; R3 waiver + Go-first READMEs
- CI `fenpod-host` uploads `dist/fenpod-host/` artifacts; `RELEASING.md` documents Go release path
- Update install scripts to curl binary / Homebrew — **R4 offline:** `install.sh` prefers Go when toolchain present (`--python` / `--pypi` for Click); Homebrew docs lead with `fenpod-go.rb` (Python formula still ships until R2)
- Remove Python orchestrator from CI mirror (keep sumex/tardoc pytest) — **waived** while Sumex/TARDOC / `test-host` need Click ([python-host-deprecation.md](python-host-deprecation.md) R3)
- Archive or slim `packages/fenpod-orchestrator/` to PS harness + docs until §18.2 allows PS deletion

**Final gate (release checklist)**

| # | Check |
|---|--------|
| R1 | Tier 1 CI: `go test ./packages/...` |
| R2 | Tier 3: `./scripts/e2e-qemu-local.sh --from-scratch --apply-guest` with Go binary only |
| R3 | §18.2 complete on Go host + agent (no Python orchestrator in path) **or** explicit waiver documenting remaining PS |
| R4 | Docs / install guide updated |
| R5 | Observability rules still hold (failure_report paths, guest feedback, `/ui/`) |
| R6 | Lessons L1–L7 still enforced by tests (fail-closed, dual channel, handoff, SetupComplete) |

---

## CI changes (incremental)

```mermaid
flowchart TB
  PR["Pull request"]

  subgraph ci ["GitHub Actions CI"]
    J1["fenpod-agent<br/>go test + cross-compile"]
    J2["fenpod-host NEW<br/>go test fenpod-core + fenpod"]
    J3["fenpod-orchestrator<br/>pytest offline"]
    J4["powershell-syntax"]
    PARITY["host-parity.sh"]
  end

  PR --> J1
  PR --> J2
  PR --> J3
  PR --> J4
  J2 --> PARITY
  J3 --> PARITY
```

Extend CI with a `fenpod-host` job (Phase 0+). Keep Python pytest until Phase 6. Both must pass during Phases 1–5.

Update `scripts/run-tests.sh` with `--go-host` and `--host-parity`.

---

## Command / flag compatibility matrix

Go CLI must preserve user-facing contracts (ADR 0002):

| Area | Must preserve |
|------|----------------|
| Env vars | `FENPOD_*`, `QEMU_*`, `VM_USER`, `VM_PASSWORD`, `NO_COLOR`, `FENPOD_PLAIN` |
| Project | `--project`, `FENPOD_PROJECT_DIR`, `fenpod.toml` paths |
| State | `state/target.yaml`, `state-v1.schema.json` |
| Guest | `FENPOD_AGENT_*` (tasks / fallback / ports / token). `FENPOD_GUEST_EXEC` may remain as no-op for compat |
| Output | `--format json` on catalog, state, plan, doctor, list-vms |
| Network | Standard NAT matrix + project `[network]` / `include_standard` |

Breaking changes require ADR + major version bump.

---

## Risk register (migration-specific)

| Risk | Mitigation |
|------|------------|
| Silent behavior drift | Contract tests + dual-run `host-parity.sh` |
| **Install handoff under-ported** | Dedicated Phase 2 package + goldens for soft/hard eject, RESET deferral, handoff-safe non-trigger; Tier 3 partial gate |
| ISO repack platform bugs | Keep xorriso/hdiutil subprocess; port repack tests verbatim |
| `scratch_reliability` treated as “nice to have” | Phase 3 gate rows for apply health / diagnose / audit |
| Long Tier 3 feedback loop | Agent harness every PR; Tier 3 nightly / phase sign-off |
| TUI blocks automation | `--format json` and `FENPOD_PLAIN=1` always bypass TUI |
| Doc drift (WinRM-default narratives) | This reality-check section; trust `factory.py` over old dual-backend prose |
| Premature PS deletion | §18.2 evidence required; independent of host language |
| Contributor confusion | `FENPOD_HOST_IMPL` + README banner during transition |

---

## Phase sign-off template

Copy into each phase PR description:

```markdown
## Host Go migration — Phase N sign-off

- [ ] Gate table G{N}.* all checked (paste command output links)
- [ ] Hard-earned lessons touched this phase: list L# or "none"
- [ ] Python tests touched: list files or "none"
- [ ] Go tests added: list packages
- [ ] Contract goldens updated: yes/no
- [ ] Tier 3 run (if required): date + host + ISO + duration
- [ ] Docs updated: yes/no
```

---

## Suggested first PR (Phase 0)

1. Add `packages/fenpod-core` with catalog `Plan` + `ValidatePlan` moved from agent.
2. Add `packages/fenpod/cmd/fenpod/main.go` with `version` subcommand.
3. Add `packages/fenpod/testdata/contracts/catalog/plan-valid.json` from Python fixtures.
4. Add `scripts/host-parity.sh` comparing Python vs Go version JSON.
5. Wire CI job `fenpod-host` (core + version only).

This establishes the test and module pattern without touching QEMU or guest exec.

---

## What changed in this revision (vs first draft)

| Topic | Old assumption | Current plan |
|-------|----------------|--------------|
| Guest exec | WinRM default / agent opt-in; optional Phase 7 WinRM | **Agent-only**; Phase 7 **cancelled** |
| Size | ~40k LOC / ~147 tests | **~53k LOC / 237 modules / 173 tests** |
| Phase 2 | “QEMU + ISO + artifact” | Explicit **install handoff + phase classifier + stall detector** (8–12 weeks) |
| Hardening | Short mentions | First-class **lessons L1–L32** + Phase 3 `scratch_reliability` |
| Dual channel | Implicit | Documented as **permanent architecture** |
| Display | Underspecified | **ramfb + RDP**; SPICE not MVP |
| Prerequisites | `FENPOD_GUEST_EXEC=agent` exports | Env mostly obsolete; tasks default on |

---

## References

- Python test entry / agent harness: removed with the Python host (2026-11-17); Go tests under `packages/fenpod/` and `packages/fenpod-agent/` (`./scripts/run-tests.sh`)
- E2e scripts: `scripts/e2e-qemu-local.sh`, `scripts/e2e-agent-qemu-local.sh`
- Offline CI mirror: `scripts/run-tests.sh --ci-mirror`
- Agent gate checklist: [agent-ps-migration.md §18.2](agent-ps-migration.md#182-validation-checklist-qemu-from-scratch)
- Observability rule: `.cursor/rules/observability-first-automation.mdc`
- QEMU / handoff scars: `docs/qemu.md`
