# Agent-first cutover (`feat/agent-replace-winrm-and-ps`)

**Status (2026-10):** Branch **merged** (PR #6). **WinRM guest exec decision is complete** — backend removed; host is agent-only.

What remains is **§18.2 live evidence** (G1–G14 on a scratch QEMU VM) before **§18.3 PowerShell orchestration deletion**.

## Specs

- [fenpod-guest-automation-agent-design.md](fenpod-guest-automation-agent-design.md) — §18.2 gate, §18.3 PS deletion
- [agent-ps-migration.md](agent-ps-migration.md) — decision status + task matrix
- [dual-backend-history.md](dual-backend-history.md) — historical NAT / checklist (formerly `DUAL_BACKEND.md`)

## Environment matrix

| Variable | Shipped default | Strict §18.2 run |
|----------|-----------------|------------------|
| `FENPOD_GUEST_EXEC` | ignored (agent always) | ignored |
| `FENPOD_AGENT_USE_TASKS` | **on** | `1` |
| `FENPOD_AGENT_TASKS_FALLBACK` | **off** | `0` |

## Commands

```bash
# Agent e2e (shipped defaults)
./scripts/e2e-agent-qemu-local.sh --from-scratch --apply-guest

# Strict gate re-run (VM must exist)
./scripts/e2e-agent-qemu-local.sh --strict --apply-guest

# Automated gate subset (VM running, NAT :18080)
./scripts/agent-gate-checklist.sh --vm-name FenpodTest
```

Evidence JSON: `.cache/fenpod/agent-gate-evidence/gate-<timestamp>.json`

## Gate evidence template (paste when signing §18.2)

```json
{
  "stamp": "20260616T120000Z",
  "base_url": "http://127.0.0.1:18080",
  "summary": { "pass": 14, "fail": 0, "manual_or_skip": 0 },
  "job_ids": ["catalog-plan-..."],
  "notes": "G1-G14 verified via projects/test apply-guest"
}
```

Do **not** delete guest orchestration `.ps1` until all §18.2 rows are signed off. WinRM must not be restored.
