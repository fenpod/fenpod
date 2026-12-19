---
title: Local VM end-to-end testing
description: Tiered e2e strategy for Fenpod — offline Go tests in CI, Go CLI gates against a live VM, and scripts/e2e-qemu-local.sh for the full lifecycle.
editLink: https://github.com/fenpod/fenpod/edit/main/docs/e2e-local.md
---

# Local VM end-to-end testing

CI runs **offline** Go tests and CLI smoke only (no VM): the Linux jobs on every pull request and push to `main`, the macOS and Windows jobs weekly or on demand. `./scripts/run-tests.sh` is Go-only. Full VM e2e is **local-only** by design — see [Risk register — CI without QEMU VM](architecture/RISK_REGISTER.md).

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

## Workspaces

- [`projects/test/`](https://github.com/fenpod/fenpod/tree/main/projects/test) — the project `scripts/e2e-qemu-local.sh` uses by default (`fenpod.toml` + `state/target.yaml` with `runtime.hypervisor: qemu`). Point the script at another project with `FENPOD_PROJECT_DIR`; that project needs a `state/target.yaml` too.
- [`projects/e2e-test/`](https://github.com/fenpod/fenpod/tree/main/projects/e2e-test) — configuration fixture for the offline check below (`dev-minimal` deploy profile, VM name **`FenpodE2e`**); it has no state file, so the e2e script does not run on it.

```bash
fenpod project validate projects/e2e-test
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

**Agent structured tasks:** Tier 3 runs drive the guest through fenpod-agent tasks only; there is no PowerShell fallback. Full rebuild with guest apply:

```bash
FENPOD_E2E_ALLOW_DESTROY=1 ./scripts/e2e-qemu-local.sh --from-scratch --apply-guest
```

**Agent-first e2e** (§18.2 gate helper):

```bash
./scripts/e2e-agent-qemu-local.sh --from-scratch --apply-guest
fenpod agent-gate-checklist --vm-name <VM_NAME>   # (scripts/agent-gate-checklist.sh wraps this)
```

See [agent-ps-migration.md](https://github.com/fenpod/fenpod/blob/main/docs/architecture/agent-ps-migration.md) for the §18.2 checklist.

Options: `--from-scratch`, `--no-create-vm`, `--skip-vm`, `--apply-guest`, `--teardown`, `--preflight`. Run `./scripts/e2e-qemu-local.sh --help`.

**Host readiness (no wipe):**

```bash
./scripts/e2e-qemu-local.sh --preflight
```

`--from-scratch` and `--teardown` require `FENPOD_E2E_ALLOW_DESTROY=1` (they destroy `~/.fenpod/qemu/<vm>/`).

First run can take **30–90+ minutes** (ISO download, Windows install, provisioning). Later runs should reuse the VM:

```bash
fenpod resume          # or: fenpod project up (starts the existing VM)
./scripts/e2e-qemu-local.sh --skip-vm
```

## Tier 2 — repeatable gate (VM running)

```bash
./scripts/e2e-qemu-local.sh --skip-vm                       # Go CLI gates on the running VM (projects/test)
fenpod check-guest --project projects/test                  # guest agent ping only
fenpod tardoc-validate --integration-only                    # Fenpod Pro: TARDOC REST checks
```

The Tier 2 gates only touch a live VM when you run them explicitly.

Guest credentials: **`VM_USER`** / **`VM_PASSWORD`** (defaults `FenpodVm` / `FenpodVm!ChangeMe`).

## Script tiers at a glance

`scripts/e2e-qemu-local.sh` reads `state/target.yaml` of the project (or `state/target-qemu.yaml` when that file exists, which it then copies over `target.yaml` for the run). QEMU is the only hypervisor.

| Tier | What | How |
|------|------|-----|
| **1** | Profile, argv, launch smoke | `./scripts/run-tests.sh --qemu-linux` |
| **2** | Agent health (VM running) | `VM_NAME=… ./scripts/e2e-qemu-local.sh --skip-vm` |
| **3** | Full scratch install | `fenpod project up --project projects/test --from-scratch` |
| **3 (script)** | Same, plus the Tier 2 gates | `./scripts/e2e-qemu-local.sh` |

Tier 2 requires a running QEMU VM with fenpod-agent on `localhost:18080`. Tier 3 is manual (30–90+ min). Helper script:

```bash
FENPOD_E2E_ALLOW_DESTROY=1 ./scripts/e2e-qemu-local.sh --from-scratch   # projects/test, wipes the VM disk first
./scripts/e2e-qemu-local.sh --skip-vm        # Tier 2 only when VM is running
./scripts/e2e-qemu-local.sh --apply-guest    # also probes the REST forward on :34228 (Sumex example workload, Fenpod Pro)
```

### Check a host end to end, with timings

`scripts/speed-check.sh` builds a project's VM from scratch twice, installs its
software each time, stops the VM, and prints how long each phase took. It is the
quickest way to confirm a host (macOS on Apple Silicon, Linux on x64 or ARM64)
runs the whole flow, and to compare a first build with a rebuild.

```bash
./scripts/speed-check.sh --windows-iso ~/Downloads/Win11_ARM64.iso      # projects/dev-minimal
FENPOD=./bin/fenpod ./scripts/speed-check.sh --windows-iso … --runs 1   # one build, a locally built binary
```

It destroys and rebuilds the VM named by `--vm-name` (default `fenpod-speed-check`),
and exits non-zero when a build fails or Windows does not shut down cleanly.

## Tier 1 — CI-equivalent (no VM)

`scripts/ci-local.sh` runs the Linux jobs of `.github/workflows/ci.yml` and the scheduled
Tier-3 smoke workflow on a clean checkout of `HEAD` (no Pro overlay, like GitHub) with the Go version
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
