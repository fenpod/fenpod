---
title: Local VM end-to-end testing
description: Tiered e2e strategy for Fenpod — offline Go tests in CI, Go CLI gates against a live VM, and scripts/e2e-qemu-local.sh for the full lifecycle.
editLink: https://github.com/fenpod/fenpod/edit/main/docs/e2e-local.md
---

# Local VM end-to-end testing

PR CI runs **offline** Go tests and CLI smoke only (no QEMU). There is no Python test suite any more (`./scripts/run-tests.sh` is Go-only). Full VM e2e is **local-only** by design — see [Risk register — CI without QEMU VM](architecture/RISK_REGISTER.md).

## Test pyramid

```mermaid
flowchart TB
  T3["Tier 3 - Full lifecycle<br/>e2e-qemu-local.sh<br/>30-90+ min local only"]
  T2["Tier 2 - Live VM gates<br/>e2e-qemu-local.sh --skip-vm"]
  T1["Tier 1 - Offline CI<br/>go test + CLI smoke every PR"]

  T3 --> T2 --> T1
```

```mermaid
flowchart LR
  subgraph ci ["GitHub Actions CI"]
    OFF["Tier 1 offline tests"]
  end

  subgraph local ["Developer machine"]
    VM["QEMU + Windows ISO"]
    T2L["Tier 2 Go CLI gates"]
    T3L["Tier 3 scratch install"]
  end

  OFF -.->|no VM| CI_OK["Merge gate"]
  VM --> T2L --> T3L
  T3L -.->|phase sign-off| RELEASE["Release confidence"]
```

## Tiers

| Tier | What | How |
|------|------|-----|
| **1** | CLI, state, QEMU argv, agent protocol | `./scripts/run-tests.sh` (Go only, no VM) |
| **2** | Guest agent + REST (VM already running) | `./scripts/e2e-qemu-local.sh --skip-vm` (guest agent ping, destroy-vm dispatch; validator probe with `--apply-guest`) |
| **3** | Create VM → provision → test | `./scripts/e2e-qemu-local.sh` |

## Canonical workspace

[`projects/e2e-test/`](https://github.com/fenpod/fenpod/tree/main/projects/e2e-test) — `dev-minimal` deploy profile, VM name **`FenpodE2e`** (avoids clashing with `TardocVm`).

```bash
export FENPOD_PROJECT_DIR="$PWD/projects/e2e-test"
fenpod project validate
```

## Tier 3 — full lifecycle (first time)

```mermaid
sequenceDiagram
  participant Dev as Developer
  participant Script as e2e-qemu-local.sh
  participant W as fenpod CLI
  participant Q as QEMU VM
  participant G as Guest Windows
  participant T as Tier 2 gates (fenpod CLI)

  Dev->>Script: "from-scratch apply-guest"
  Script->>W: "project up create-vm"
  W->>Q: create-vm + unattended install
  Q->>G: Windows install + provisioning
  W->>G: apply-guest (catalog / agent tasks)
  Script->>T: "check-guest + destroy-vm dispatch"
  T-->>Dev: pass / fail
```

Prerequisites: QEMU 7.2+, correct Windows ISO for your host CPU ([Windows ISO](https://fenpod.com/windows-iso)), Go toolchain (the script builds `bin/fenpod` via `./scripts/build-fenpod.sh`; override with `FENPOD_GO_BIN`).

```bash
./scripts/e2e-qemu-local.sh
```

**Agent structured tasks (default):** Tier 3 runs use fenpod-agent. For a strict gate (no PS fallback):

```bash
export FENPOD_AGENT_USE_TASKS=1
export FENPOD_AGENT_TASKS_FALLBACK=0
./scripts/e2e-qemu-local.sh --from-scratch --apply-guest
```

**Agent-first e2e** (§18.2 gate helper):

```bash
./scripts/e2e-agent-qemu-local.sh --from-scratch --apply-guest
fenpod agent-gate-checklist --vm-name <VM_NAME>   # (scripts/agent-gate-checklist.sh wraps this)
```

See [agent-first-branch.md](https://github.com/fenpod/fenpod/blob/main/docs/architecture/agent-first-branch.md) and [agent-ps-migration.md](https://github.com/fenpod/fenpod/blob/main/docs/architecture/agent-ps-migration.md) for the §18.2 checklist.

Options: `--from-scratch`, `--no-create-vm`, `--skip-vm`, `--apply-guest`, `--teardown`, `--preflight`. Run `./scripts/e2e-qemu-local.sh --help`.

**Host readiness (no wipe):**

```bash
./scripts/e2e-qemu-local.sh --preflight
```

Live G3.6 still requires `FENPOD_E2E_ALLOW_DESTROY=1` with `--from-scratch` (destroys `~/.fenpod/qemu/<vm>/`). (`FENPOD_HOST_IMPL=python` is rejected — the Python host was removed on 2026-11-17.)

First run can take **30–90+ minutes** (ISO download, Windows install, provisioning). Later runs should reuse the VM:

```bash
fenpod resume          # or: fenpod project up (starts the existing VM)
./scripts/e2e-qemu-local.sh --skip-vm
```

## Tier 2 — repeatable gate (VM running)

```bash
export FENPOD_PROJECT_DIR="$PWD/projects/e2e-test"
./scripts/e2e-qemu-local.sh --skip-vm                       # Go CLI gates on the running VM
fenpod check-guest --project "$FENPOD_PROJECT_DIR"          # guest agent ping only
fenpod tardoc-validate --integration-only                    # Fenpod Pro: TARDOC REST checks
```

The Tier 2 gates replaced the old pytest `-m e2e` / `-m qemu_e2e` suites and the `fenpod test-host` command; they only touch a live VM when you run them explicitly.

Guest credentials: **`VM_USER`** / **`VM_PASSWORD`** (defaults `TardocVm` / `TardocVm!ChangeMe`).

## QEMU backend (opt-in)

QEMU e2e above uses `projects/e2e-test`. For **QEMU** (`runtime.hypervisor: qemu`), use [`projects/test/state/target-qemu.yaml`](../projects/test/state/target-qemu.yaml) and see [dual-backend history](https://github.com/fenpod/fenpod/blob/main/docs/architecture/dual-backend-history.md).

| Tier | What | How |
|------|------|-----|
| **1** | Profile, argv, launch smoke | `./scripts/run-tests.sh --qemu-linux` |
| **2** | Agent health (VM running) | `VM_NAME=… ./scripts/e2e-qemu-local.sh --skip-vm` |
| **3** | Full scratch install | `fenpod project up --project projects/test --from-scratch` with QEMU state |
| **3 (script)** | Same as Tier 3 QEMU script | `./scripts/e2e-qemu-local.sh` (swaps in `target-qemu.yaml`) |

Tier 2 requires a running QEMU VM with fenpod-agent on `localhost:18080`. Tier 3 is manual (30–90+ min). Helper script:

```bash
./scripts/e2e-qemu-local.sh --from-scratch   # uses projects/test + target-qemu.yaml
./scripts/e2e-qemu-local.sh --skip-vm        # Tier 2 only when VM is running
./scripts/e2e-qemu-local.sh --apply-guest    # Tier 0.3: includes validator :34228 probe
```

## Tier 1 — CI-equivalent (no VM)

`scripts/ci-local.sh` runs the Linux jobs of `.github/workflows/ci.yml` and the nightly
Tier-3 workflow on a clean checkout of `HEAD` (no Pro overlay, like GitHub) with the Go version
CI pins. `--working-tree` tests uncommitted changes and the Pro overlay instead, `--job NAME`
picks jobs (`--list`), and logs of failed jobs are kept. The Windows and macOS runner jobs
are not run locally; the Linux jobs cross-compile and vet for those targets.

```bash
./scripts/run-tests.sh                 # Go agent + host tests, smoke, setup-host, TARDOC (Pro)
./scripts/run-tests.sh --ci-mirror     # same targets as CI, on your working tree
./scripts/ci-local.sh --parallel       # the CI jobs themselves: clean checkout of HEAD, CI's Go version
fenpod validate-state examples/state/demo-minimal-windows.json
```

## Related

- [Getting started](onboarding.md) — **Local VM end-to-end testing** section and Track D (generic dev VM)
- [projects/e2e-test/README.md](https://github.com/fenpod/fenpod/blob/main/projects/e2e-test/README.md)
- [windows-vm README](https://github.com/fenpod/fenpod/blob/main/packages/windows-vm/README.md)
