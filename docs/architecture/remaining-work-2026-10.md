# Remaining work (dependency order)

Status as of **2026-10** (post agent-replace-WinRM merge). **QEMU-only** hypervisor. **Agent-only** guest exec.

## Decision vs evidence

| Item | Status |
|------|--------|
| WinRM vs agent (guest control plane) | **Done** — agent-only; WinRM/`pywinrm` removed |
| §18.2 live G1–G14 on existing VM | **Done** 2026-10-06 |
| §18.2 scratch QEMU evidence | **Done** 2026-10-06 (`e2e-agent-qemu-local.sh --strict --from-scratch --apply-guest` + gate `gate-20261006T095914Z.json` post-§18.3) |
| Delete guest orchestration `.ps1` (§18.3) | **Done** 2026-10-06 |

## Tier 0 — Live gates (manual sign-off)

| # | Task | Depends on | Status |
|---|------|------------|--------|
| 0.1 | QEMU: `fenpod destroy-vm` + `project up --from-scratch` on darwin:arm64 | QEMU fixes in tree | **Done** 2026-10-06 |
| 0.2 | ~~WinRM smoke~~ | — | **Retired** (WinRM backend removed) |
| 0.3 | QEMU e2e: scratch → **agent** ready → `apply --guest` → project probes | 3.x, 5.x | **Done** 2026-10-06 (`e2e-agent-qemu-local.sh --strict --from-scratch --apply-guest`; validator REST skipped on `projects/test`) |

## Tier 1 — Guest channel (historical; complete)

| # | Task | Status |
|---|------|--------|
| 1.x | Guest exec helpers, convergence, automate wait | **Done** (now agent-backed) |

## Tier 2 — Hypervisor plumbing

| # | Task | Status |
|---|------|--------|
| 2.x | Destroy dispatch, project up QEMU-only, thin `create_vm` | **Done** |

## Tier 3 — QEMU darwin / Linux

| # | Task | Status |
|---|------|--------|
| 3.x | Launch argv, destroy-vm, e2e smoke, Linux KVM CI | **Done** |

## Tier 4 — Docs parity

| # | Task | Status |
|---|------|--------|
| 4.1 | Linux KVM profile validation on CI | **Done** |
| 4.2 | Parity checklist in `DUAL_BACKEND.md` | **Done** — §18.2 signed 2026-10-06 |
| 4.3 | UTM.md + README hypervisor notes | **Done** |

## Tier 5 — Agent structured tasks

| # | Task | Depends on | Status |
|---|------|------------|--------|
| 5.1 | Go task handlers | fenpod-agent | **Done** |
| 5.2 | Python wiring: agent client/tasks/convergence | 5.1 | **Done** |
| 5.3 | `FENPOD_AGENT_USE_TASKS` + `FENPOD_AGENT_TASKS_FALLBACK` | 5.2 | **Done** (tasks on / fallback off by default) |
| 5.4 | §18.2 live QEMU validation gate (G1–G14) | 0.3, 5.2 | **Done** 2026-10-06 (scratch + `agent-gate-checklist.sh --from-scratch`) |
| 5.5a | Remove WinRM backend / pywinrm | — | **Done** |
| 5.5b | Remove PowerShell orchestration scripts | 5.4 | **Done** 2026-10-06 (specialize stage + recipes kept) |

Docs: [docs/architecture/agent-ps-migration.md](../../docs/architecture/agent-ps-migration.md), [dual-backend-history.md](dual-backend-history.md).

**Policy:** Agent is the only guest exec backend. §18.2 scratch evidence is signed; §18.3 PowerShell orchestration is removed from ISO/harness (specialize + recipes remain). Do not restore WinRM.

## DRY checklist (plan appendix)

- [x] No catalog logic under `drivers/qemu/`
- [x] Autounattend hooks in `drivers/unattend/hooks.py`
- [x] `qemu/create_vm.py` ≤ ~150 lines (thin re-export; logic in `qemu_create_*.py`)
- [x] `guest_convergence.py` via guest helpers (agent)
- [x] Parity tests share `CreateVmSpec` (`test_hypervisor_create_spec_parity.py`)
- [x] Shared `build_create_spec_from_env` (`drivers/vm/build_create_spec.py`)
