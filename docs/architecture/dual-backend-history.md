> **Status (2026-10):** Guest exec is **agent-only**. WinRM backend and `pywinrm` are **removed**. `FENPOD_GUEST_EXEC` is ignored. This file is kept as a **historical / NAT reference** plus the remaining §18.2 sign-off checklist for PowerShell deletion.
>
> Current policy: [docs/architecture/agent-ps-migration.md](../../docs/architecture/agent-ps-migration.md).

# Dual backend reference (historical)

Fenpod once tracked **two independent “dual backend” concepts**. Only the hypervisor note remains live; guest exec dual-backend is closed.

```mermaid
flowchart TB
  subgraph concepts ["Axes"]
    GUEST["Guest exec backend<br/>CLOSED: agent-only"]
    HYP["Hypervisor<br/>QEMU"]
  end

  GUEST --> AGENT["Agent HTTP<br/>18080 to 8080"]
  HYP --> QEMU["QEMU<br/>runtime.hypervisor: qemu"]
  HYP --> UTM["UTM optional GUI<br/>not required for automation"]
```

| Concept | What varies | Current default |
|---------|-------------|-----------------|
| **Guest exec backend** | How the host runs commands on the guest | **Agent HTTP only** (`:18080→8080`). WinRM removed. |
| **Hypervisor** | How the VM is launched | QEMU (`runtime.hypervisor: qemu`); UTM is optional GUI — see [UTM.md](../../packages/windows-vm/UTM.md) |

**Agent vs PowerShell** (script retention, §18.2 gate): [docs/architecture/agent-ps-migration.md](../../docs/architecture/agent-ps-migration.md).

---

## Guest exec (current)

```mermaid
flowchart TD
  AG["AgentGuestExecBackend"]
  TASKS{"FENPOD_AGENT_USE_TASKS<br/>default on"}
  GO["POST /v1/tasks/..."]
  JOBS["POST /v1/jobs raw"]
  FB{"FENPOD_AGENT_TASKS_FALLBACK<br/>default off"}
  PS["PS harness scripts"]
  FAIL["Fail closed"]

  AG --> TASKS
  TASKS -->|on| GO
  TASKS -->|off| JOBS
  GO --> FB
  FB -->|on| PS
  FB -->|off| FAIL
```

Factory: `drivers/factory.py` → always `AgentGuestExecBackend`.

| Setting | Default | Notes |
|---------|---------|--------|
| Guest backend | agent | `FENPOD_GUEST_EXEC` ignored |
| `FENPOD_AGENT_USE_TASKS` | **on** | Structured tasks |
| `FENPOD_AGENT_TASKS_FALLBACK` | **off** | Fail closed unless opt-in |

Readiness and install handoff use `drivers/guest/readiness.py` → agent `/v1/health` + `/v1/info`.

```mermaid
flowchart LR
  HOST["Host localhost"]
  subgraph nat ["QEMU NAT forwards"]
    P18080[":18080 Agent"]
    P3389[":3389 RDP"]
    P34228[":34228 Validator"]
    P18765["Host :18765 Artifact HTTP<br/>guest sees 10.0.2.2"]
  end
  subgraph guest_ports ["Guest"]
    G8080[":8080"]
    G3389[":3389"]
    G34228[":34228"]
  end

  HOST --> P18080 --> G8080
  HOST --> P3389 --> G3389
  HOST --> P34228 --> G34228
  HOST --> P18765
```

*(Historical WinRM `:5985` forwarding is gone with the WinRM backend.)*

---

## Hypervisor: QEMU

Fenpod targets **QEMU** for macOS and Linux (`runtime.hypervisor: qemu`).

- **Details:** [docs/qemu.md](../qemu.md) — env vars, clean reinstall, install handoff.
- **E2E:** [docs/e2e-local.md](../../docs/e2e-local.md) — Tier 3 scratch install via `./scripts/e2e-qemu-local.sh` / `e2e-agent-qemu-local.sh`.
- **Optional GUI:** [UTM.md](../../packages/windows-vm/UTM.md) — Apple Silicon QEMU front-end; not required for automation.

---

## Parity checklist — agent path (§18.2)

Use this for **QEMU scratch → guest apply**. Signed **2026-10-06** (`e2e-agent-qemu-local.sh --strict --from-scratch --apply-guest` + `agent-gate-checklist.sh --from-scratch --vm-name fenpod-test-arm64`). Full gate table: [agent-ps-migration.md §18.2](../../docs/architecture/agent-ps-migration.md#182-validation-checklist-qemu-from-scratch).

- [x] **A.1** G1–G5: ISO artifacts, bootstrap, NAT health, debug UI
- [x] **A.2** G6–G9: file API, artifact HTTP, progress, async jobs
- [x] **A.3** G10–G12: structured task, catalog plan without PS hot path, provision check
- [x] **A.4** G13–G14: automate handoff on agent; failure UX with `/ui/` hint
- [x] **A.5** Evidence JSON under `.cache/fenpod/agent-gate-evidence/` attached to sign-off

**WinRM path checklist:** retired (backend deleted).

**Sign-off:** local darwin:arm64 **Date:** 2026-10-06 **Notes:** `projects/test` / `fenpod-test-arm64`; validator REST skipped; `test_qemu_agent_ping_when_vm_running` import bug fixed same day.

---

## Related modules

The file names below are from the removed Python host; the Go equivalents live under `packages/fenpod/internal/` (`agent`, `qemu`, `executor`).

| Area | Files |
|------|-------|
| Guest exec factory | `drivers/factory.py`, `drivers/protocols.py` |
| Agent | `drivers/guest/agent_backend.py`, `agent_client.py`, `agent_tasks.py` |
| NAT ports | `drivers/network/nat_ports.py` |
| Convergence | `executor/guest_convergence.py` |
