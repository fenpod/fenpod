# Fenpod Guest Automation Agent — Specification

> **Historical design document.** This is the original specification of the guest agent, written while the host was the Python `fenpod-orchestrator` in a repository then called `windows-vm-harness`. It is kept for the reasoning behind the agent API. **Paths, module names and commands of the Python era below no longer exist**: the Python host was removed on 2026-11-17, the host side (agent client, readiness, task dispatch, artifact HTTP) is implemented in Go under `packages/fenpod/internal/` and tested with `./scripts/run-tests.sh`, and guest assets moved from `packages/fenpod-orchestrator/windows-vm/` to `packages/windows-vm/`. For current behaviour read [`packages/fenpod-agent/README.md`](../../packages/fenpod-agent/README.md) and [agent-ps-migration.md](agent-ps-migration.md); for the Python history see [python-host-deprecation.md](python-host-deprecation.md).

Greenfield specification for Fenpod guest automation: a **CGO-free Go agent** (`fenpod-agent.exe`) as the **only** guest control plane, integrated with the Python orchestrator and host artifact HTTP server.

**Greenfield rule:** Fenpod has never shipped. This document defines the **shipping** design only — **no WinRM**, **no PowerShell guest orchestration**, **no compatibility modes**, **no dual backends** at release.

**Implementation safety rule:** WinRM guest exec is already removed. Prove the agent path on a **real QEMU VM** (install → bootstrap → API → tasks) via §18.2 **before** deleting remaining PowerShell orchestration scripts (§18.3). Do not reintroduce WinRM.

**Audience:** implementers working in `packages/fenpod-orchestrator`, `packages/fenpod-agent`, and `windows-vm/`.

---

## Document map

| § | Topic |
|---|--------|
| 1 | Scope, goals, success criteria |
| 2 | Interim repo scaffolding (delete, do not extend) |
| 3 | Target architecture |
| 4 | Dual HTTP channels (artifact server + agent) |
| 5 | Go agent: language choice and build rules |
| 6 | Guest deployment footprint |
| 7 | Unattended install provisioning (timeline, single binary, agent bootstrap) |
| 8 | Networking and NAT |
| 9 | Guest agent HTTP API and debug web UI |
| 10 | Files, jobs, tasks, progress |
| 11 | Guest orchestration model (Go tasks only) |
| 12 | Unattend hooks, repo cleanup inventory, task mapping |
| 13 | Python orchestrator integration |
| 14 | Windows platform features |
| 15 | Security, hardening, and signing |
| 16 | Repository layout and release pipeline |
| 17 | Testing strategy |
| 18 | Implementation build order + VM validation gate |
| 19 | Milestones, configuration, CLI |
| 20 | Design decisions and implementation starter |
| 21 | Install & setup flows (target design) |
---

## Implementation status (2026-10)

Snapshot of what is **in the repo today** vs **still pending**.

| Area | Status | Notes |
|------|--------|-------|
| **Decision: guest control plane = agent** | **Done** | WinRM backend + `pywinrm` deleted; factory agent-only |
| `packages/fenpod-agent` — HTTP API, service, `/ui` | **Done** | Includes tray, native providers |
| Provisioning ISO staging (`fenpod-agent.exe`, token) | **Done** | PS scripts still staged until §18.3 |
| `AgentGuestExecBackend`, NAT `:18080→8080` | **Done** | Default (not opt-in); `FENPOD_GUEST_EXEC` ignored |
| Structured tasks + catalog providers | **Done** | Go handlers in `internal/tasks/` |
| Python task wiring + optional PS fallback | **Done** | Tasks **on** by default; fallback **off** by default |
| §18.2 QEMU validation gate (live VM G1–G14) | **Done** (scratch 2026-10-06) | Unlock §18.3 — see [agent-ps-migration.md](agent-ps-migration.md) |
| Delete guest orchestration `.ps1` (§18.3) | **Done** 2026-10-06 | Specialize stage + recipes kept |
| `post_script` agent parity | **Done** (staging required) | Agent runs hooks; host stages scripts via ISO/apply |
| Full software inventory JSON | **Done** (best-effort features/appx) | Agent task returns v1 JSON |

**Policy:** Agent is the only guest exec backend. Keep PS harness scripts until §18.2 evidence unlocks §18.3 deletion. Do not restore WinRM.


## 1. Scope, goals, success criteria

### 1.1 Problem

Windows guest automation via remote PowerShell/WinRM is fragile: bootstrap ordering, encoded-command limits, poor host-side testability, and weak install observability.

### 1.2 Solution

Introduce **`fenpod-agent`**, a guest-side Go binary that:

- Exposes a small versioned HTTP API (`/v1/…`) for files, jobs, and structured tasks.
- Pulls harness/workspace assets from the **existing host artifact HTTP server** (`10.0.2.2:18765`).
- Posts progress events using the **existing** `ProgressEvent` JSON schema.
- Implements all guest orchestration as compiled, unit-testable Go tasks.
- Ships on the guest as **`fenpod-agent.exe` + `config.json` + `token.txt` only** — one binary for SetupComplete through steady state (§7).
- Provisions at **SetupComplete (SYSTEM)** and persists as a **fully privileged** Windows service for post-install automation (§14).
- Serves a **token-gated debug web UI** at `/ui` for live state, jobs, and install logs (§9.2).

The Python CLI (`fenpod-orchestrator`) remains the **manager**: VM lifecycle, catalog planning, TUI, failure reporting. No separate `fenpod` binary.

### 1.3 Goals

The agent must support:

- Upload/download of guest files and logs (host-initiated via agent API).
- Controlled command and task execution with timeouts and audit logs.
- Progress reporting compatible with today's TUI/progress bar.
- Early bootstrap during unattended Windows install (SYSTEM context).
- Registry, service, installer, and reboot operations without PowerShell as the orchestration backbone.
- **Full privilege** as `LocalSystem` for all automation and diagnostics (no UAC prompts, HKLM, services).
- **Operator debug UI** in the browser (via host NAT) to inspect jobs, logs, markers, and setup failures without RDP.
- **Simplify install flows** — one guest readiness model, one verify gate, fewer ISO-staged scripts (§21).

### 1.4 Non-goals

- Replacing the host artifact HTTP server (`artifact_server.py`).
- Becoming a general-purpose remote administration tool exposed to LAN/internet.
- WinRM, pywinrm, or any second guest exec backend.
- PowerShell as a guest orchestration layer (vendor `msiexec` / `winget` invoked as subprocesses from Go is fine).

### 1.5 Success criteria

Fenpod guest automation is complete when:

1. `project up --from-scratch --apply-guest` on QEMU uses **only** the guest agent for catalog apply, file I/O, progress, and provision verification.
2. Host-side pytest covers the agent client, readiness wait, and progress schema **without** a running VM.
3. **No** `pywinrm` dependency in the orchestrator package.
4. Provisioning ISO contains **`fenpod-agent.exe` + `config.json` + `token.txt`**; SetupComplete runs **`fenpod-agent bootstrap`** (cmd), not PowerShell.
5. Guest failures land in `.fenpod/guest-diagnostics/latest.log` via agent file pull; automate prints **`http://127.0.0.1:18080/ui/`** on failure.
6. `artifact_server.py` remains the slirp-facing file server and progress ingest endpoint.
7. CI passes **`CGO_ENABLED=0 go build`** for `windows/amd64` and `windows/arm64`.
8. NAT forwards **`:18080→8080`** (agent) and **`:3389`** (RDP for human debug only) — **not** `:5985`.
---

## 2. Interim repo scaffolding (delete remaining PS, do not extend)

**Current (2026-10):** WinRM guest exec (`winrm_backend.py`, `pywinrm`, NAT `:5985`) is **already deleted**. Guest control plane is **agent-only**.

What remains as interim scaffolding until §18.2 evidence unlocks §18.3:

- PowerShell harness scripts under `windows-vm/*.ps1` (still staged on the provisioning ISO for recovery / optional fallback)

**Implementation rules:**

1. **Do not extend** PowerShell orchestration — port new guest behavior into the Go agent instead.
2. **Do not delete** remaining PS harness scripts until **§18.2** is signed on a scratch QEMU install (inventory §12 / §18.3).
3. **Do not restore WinRM.** `main` is agent-only; `FENPOD_GUEST_EXEC` is ignored.

The spec below describes **target (shipping) behavior**. §18 build-order text below is partly **historical** (written when WinRM was still in-tree); trust the [Implementation status](#implementation-status-2026-10) table and [agent-ps-migration.md](agent-ps-migration.md) for what is left.


---

## 3. Target architecture

```text
windows-vm-harness/
  packages/fenpod-orchestrator/   # Python manager (existing)
  packages/fenpod-agent/          # Go guest agent (new)
  packages/fenpod-protocol/       # optional shared JSON schemas

Host (macOS/Linux) — fenpod-orchestrator
  ├── Artifact HTTP :18765        guest pulls files; guest POSTs progress
  └── Agent client → :18080       host pushes jobs/tasks; browser → /ui debug (NAT to guest :8080)

Guest (Windows)
  └── fenpod-agent.exe :8080      sole control plane (Go); installed from provisioning ISO (§7.7)
```

| Concern | Design |
|---------|--------|
| Remote exec | Host → agent HTTP (`AgentGuestExecBackend`) |
| Host→guest files | Agent `artifact.fetch` + `/v1/files` |
| Guest→host logs | Host `GET /v1/files/…` and `/ui/logs` |
| Catalog install | Agent structured tasks (`/v1/tasks/…`) |
| Provision verify | `/v1/ready` + `fenpod.guest-provision-check` |
| Progress | Agent POST to artifact HTTP (same JSON schema) |
| Early setup | cmd + `fenpod-agent bootstrap` |
| Vendor one-offs | Agent raw job (`msiexec`, `winget`, etc.) — never guest PS orchestrator |
| Install debugging | **Debug web UI** (`/ui`) via NAT; RDP optional for humans |

**Principle:** One guest runtime (`fenpod-agent.exe`); one host guest client (`AgentGuestExecBackend`).

Design tasks as **plan then execute** (build `CommandSpec` on macOS/Linux, run on Windows) for testability without a VM per logic change.

---

## 4. Dual HTTP channels (artifact server + agent)

The agent **complements** `artifact_server.py`; it does **not** replace it.

```text
┌─────────────────────────────────────────────────────────────────────────┐
│  Host — fenpod-orchestrator                                             │
│  ┌────────────────────────────┐   ┌──────────────────────────────────┐  │
│  │ Artifact HTTP :18765       │   │ Agent client → localhost:18080   │  │
│  │ GET  /health, /harness/…   │   │ GET  /v1/health, POST /v1/jobs   │  │
│  │ POST /fenpod/progress/…    │   │ POST /v1/tasks/{type}            │  │
│  └─────────────▲──────────────┘   └──────────────▲───────────────────┘  │
│                │ slirp 10.0.2.2                   │ NAT hostfwd         │
└────────────────┼──────────────────────────────────┼─────────────────────┘
                 │                                  │
┌────────────────┼──────────────────────────────────┼─────────────────────┐
│  Guest         │                                  │                     │
│  fenpod-agent 127.0.0.1:8080                      │                     │
│  • GET artifact HTTP for downloads                │                     │
│  • POST progress to artifact HTTP                 │                     │
│  • run jobs / tasks locally                       │                     │
└─────────────────────────────────────────────────────────────────────────┘
```

| Server | Primary direction | Purpose |
|--------|-------------------|---------|
| **Artifact HTTP** | Host→guest files; guest→host progress | Bulk read-only serving; progress duplex without exposing guest listener on slirp |
| **Guest agent** | Host→guest control | Jobs, guest file CRUD, structured tasks, reboot/ready |

### 4.1 Progress integration (reuse schema)

Keep `progress/channel.py` contract unchanged:

| Artifact | Direction | Mechanism |
|----------|-----------|-----------|
| `host-to-guest.json` | Host→guest | `PUT /fenpod/progress/host-to-guest` |
| `guest-to-host.jsonl` | Guest→host | `POST /fenpod/progress/guest-to-host` |

Agent flow:

1. Host writes `host-to-guest.json` (unchanged).
2. Agent reads `GET http://10.0.2.2:18765/fenpod/progress/host-to-guest.json`.
3. Agent POSTs `ProgressEvent` lines (`schema`, `seq`, `run_id`, `status`, `message`, …).
4. Host `ProgressChannel` tail loop unchanged — TUI/progress bar preserved.

Removes `Fenpod-Progress.ps1` / `Write-FenpodProgress.ps1` from the critical path.

### 4.2 File delivery integration

**Host catalog staging:** `host_path_to_http_url()` → agent runs `artifact.fetch` (native Go HTTP).

**Target:** same URL construction in Python; agent executes `artifact.fetch` or internal download task:

```text
host file → http://10.0.2.2:18765/harness/… → agent writes guest path
```

Before NetKVM is up, catalog binaries live on the provisioning ISO; after network is up, agent uses artifact HTTP for additional payloads.

### 4.3 Guest→host logs

Artifact server is GET-only for file trees. **v1:** host pulls via agent `GET /v1/files/logs/…`. **Later (optional):** POST upload endpoint on artifact server if push sync is needed.

---

## 5. Go agent: language choice and build rules

### 5.1 Why Go

Go produces standalone native binaries for Windows amd64/arm64, cross-compiles from macOS/Linux CI, and covers HTTP/files/process/registry/service needs with stdlib + `golang.org/x/sys/windows`.

Alternatives considered and rejected for v1: C++ (build friction), Rust (iteration cost), .NET/VB (runtime on guest). Rust may be revisited for a hardened future rewrite.

### 5.2 Mandatory build rule (no CGO)

```text
The agent MUST be buildable with CGO_ENABLED=0.
All Go dependencies MUST be pure Go unless explicitly approved here.
The Windows agent MUST ship as a single .exe plus config/token files.
No guest-side runtime installation is allowed.
```

```bash
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -o fenpod-agent-windows-amd64.exe ./cmd/fenpod-agent
CGO_ENABLED=0 GOOS=windows GOARCH=arm64 go build -o fenpod-agent-windows-arm64.exe ./cmd/fenpod-agent
```

Avoid cgo packages (native SQLite, media bindings, etc.). CI must fail on unexpected cgo deps.

### 5.3 Approved imports

**Stdlib:** `net/http`, `encoding/json`, `os`, `io`, `os/exec`, `context`, `archive/zip`, `crypto/rand`, `crypto/subtle`, `path/filepath`, …

**Windows (compiled in, not installed on guest):**

```go
import (
    "golang.org/x/sys/windows"
    "golang.org/x/sys/windows/registry"
    "golang.org/x/sys/windows/svc"
    "golang.org/x/sys/windows/svc/mgr"
)
```

### 5.4 Capability map (pure Go)

| Feature | Package(s) |
|---------|------------|
| HTTP server/client | `net/http` |
| JSON API | `encoding/json` |
| File I/O | `os`, `io`, `path/filepath` |
| ZIP extract | `archive/zip` |
| Processes | `os/exec`, `context` |
| Auth token | `crypto/rand`, `crypto/subtle` |
| Registry | `x/sys/windows/registry` |
| Services | `x/sys/windows/svc`, `svc/mgr` |

### 5.5 Binary verification (CI)

```cmd
dumpbin /dependents .\fenpod-agent.exe
```

Expect core Windows DLLs only (`kernel32.dll`, `advapi32.dll`, `ws2_32.dll`, `ntdll.dll`) — not `VCRUNTIME140.dll` or custom third-party DLLs.

Cross-build inspection: `llvm-objdump -p fenpod-agent-windows-amd64.exe | rg "DLL Name"`.

### 5.6 `go.mod` policy

```go
module github.com/fenpod/fenpod/packages/fenpod-agent
go 1.25
require golang.org/x/sys v0.x.x
```

`golang.org/x/sys` is the only expected non-stdlib dependency for v0.1–v0.3 unless design review approves another **pure Go** module.

Router: **`net/http` only** for v0.1.

---

## 6. Guest deployment footprint

Normal guest deployment:

```text
fenpod-agent.exe
config.json
token.txt
```

Not on the guest: Go, .NET, PowerShell 7 (agent must not depend on PS), Python, Node, IIS, WinRM, OpenSSH, separate `x/sys` install, DLL bundle, VC++ redistributable for the agent.

The binary embeds application code, imported Go libraries, Go runtime, and Windows API wrappers. OS system DLLs are used at runtime — same as any native Windows program.

**Standalone** = no application runtime to install. **Not independent** of Windows itself.

Guest workdir layout (runtime):

```text
C:\ProgramData\FenpodAgent\
  config.json
  token
  files\
  jobs\
  logs\
  tmp\
```

Early bootstrap may use `C:\Fenpod\` until service install completes.

---

## 7. Unattended install provisioning

Goal: use the agent **as early as practical** (during SYSTEM SetupComplete and initial catalog) and **as late as needed** (post-OOBE apply, reboots, long-lived VM service) without maintaining two separate codebases or guest runtimes.

### 7.1 Fenpod install timeline (baseline hooks)

Provisioning spans multiple unattend passes (`drivers/unattend/hooks.py`, provisioning ISO / install USB):

| Phase | Unattend pass | Trigger | Privilege | Network | Shipping behavior |
|-------|---------------|---------|-----------|---------|-----------------|
| **A** | `windowsPE` | WinPE | SYSTEM | Limited / drivers loading | ChildCompletion reg, TPM bypass |
| **B** | `specialize` | `RunSynchronous` → `fenpod-stage.cmd` | Elevated admin | Often **no** guest IP yet | `fenpod-agent stage`: copy payload → `C:\Provisioning\fenpod`, install `SetupComplete.cmd` |
| **C** | **SetupComplete** | `SetupComplete.cmd` → `fenpod-agent bootstrap` | **SYSTEM** | **Yes** after NetKVM | UAC, initial catalog, virtio, RDP via Go tasks |
| **D** | `oobeSystem` / FirstLogon | Retry if marker missing | Interactive admin | Yes | Re-stage; **`fenpod-agent bootstrap`** (idempotent) |
| **E** | Steady state | Host `project up` / `apply --guest` | — | Yes | Agent HTTP `:18080` + artifact HTTP |

**Earliest useful agent moment:** phase **C** (SetupComplete). Phase B is copy-only (network and host NAT are usually not ready). Phase A (WinPE) is out of scope — no stable Go target, no slirp path.

**Latest useful agent moment:** phase **E** indefinitely via Windows service + NAT `18080→8080`.

Host artifact HTTP starts when the VM runs; during phase C the agent reaches `http://10.0.2.2:18765` once NetKVM is up for catalog payloads and progress POST.

```text
Timeline (simplified):

  specialize          SetupComplete (SYSTEM)           OOBE / first boot        apply --guest
       |                      |                              |                      |
  copy payload          agent bootstrap +                service already         host → agent
  (no HTTP yet)         install-service + catalog        running OR              HTTP :18080
                        (listener via service)           FirstLogon retry
```

### 7.2 Single EXE vs two staged binaries

| Approach | Guest artifacts | Pros | Cons |
|----------|-----------------|------|------|
| **A. One `fenpod-agent.exe`** | exe + config + token | One build/sign/version; same API early and late; bootstrap and service share tasks; matches CGO-free footprint | Full binary copied even when only staging files (minor — one copy) |
| **B. Two binaries** (`fenpod-bootstrap.exe` + `fenpod-agent.exe`) | two exes + config + token | Theoretical smaller early stub; separate signing profile | Two builds, drift risk, bootstrap must copy or download full agent anyway; duplicated protocol; **no meaningful runtime savings** (Go runtime in both) |
| **C. One EXE + tiny cmd helper** | exe + config + token + optional `.cmd` | Earliest specialize can stay cmd-only (copy exe); no second Go binary | Recommended hybrid — see §7.4 |

**Decision: use approach A (single EXE) with lifecycle modes (§7.3).** Do **not** split into two Go agents for v0.x.

Rationale:

1. **Size:** A CGO-free Go agent is ~8–15 MB. Splitting saves little on the install USB; Fenpod already ships virtio drivers and catalog payloads orders of magnitude larger.
2. **Capability:** SetupComplete needs MSI/registry/service/task logic — the same code as steady state. A “bootstrap-only” second binary would either duplicate that logic or shell out to the full agent anyway.
3. **Operations:** One Authenticode signature, one semver, one CI matrix row per arch.
4. **Early HTTP:** Starting the listener during SetupComplete requires the full HTTP/job stack — a stub binary would still need to hand off to the full agent before host automation works.
5. **When two binaries might return:** only if Defender/SmartScreen blocks the full agent during setup *and* a minimal signed stub is proven to fix it — treat as exception, not default.

**Not the same as “split services”:** §14’s optional future split (low-priv HTTP + SYSTEM helper **service**) is a **runtime privilege boundary**, not a second shipped EXE on the ISO.

### 7.3 One binary, lifecycle modes (recommended)

Single `fenpod-agent.exe`; behavior selected by **subcommand + config**, not by separate builds:

```text
fenpod-agent version

fenpod-agent stage
  Copy self + config + token from install media to permanent paths (no listener).
  Optional specialize helper; can remain cmd copy instead.

fenpod-agent bootstrap
  SYSTEM one-shot: dirs, token, firewall rule (narrow), install-service, write markers.
  Flags: --install-service, --config, --skip-serve

fenpod-agent serve [--foreground]
  HTTP /v1 API. --foreground for SetupComplete when service start is deferred
  or for testing; service uses run-service internally.

fenpod-agent install-service / uninstall-service / run-service
  Windows service lifecycle (LocalSystem default).
```

**Early path (SetupComplete, phase C)** — replace bulk of `Run-SetupComplete.ps1` orchestration:

```cmd
copy D:\fenpod-agent.exe "C:\Program Files\Fenpod Agent\fenpod-agent.exe"
copy D:\config.json "C:\ProgramData\FenpodAgent\config.json"
copy D:\token.txt "C:\ProgramData\FenpodAgent\token.txt"

REM Install service (persists through reboots / phase E)
"C:\Program Files\Fenpod Agent\fenpod-agent.exe" bootstrap --install-service --config "C:\ProgramData\FenpodAgent\config.json"

REM Initial catalog + virtio/RDP/UAC via agent tasks (host may poll /v1/health during create-vm)
```

SetupComplete `config.json` uses `"profile": "setup"` (task allowlist; disable raw PowerShell once tasks exist).

**Late path (phase E):** service on `127.0.0.1:8080`, host `AgentGuestExecBackend`, survives reboots.

**FirstLogon (phase D):** idempotent `bootstrap` if service/`ready.json` missing.

### 7.4 Hook integration by phase

| Phase | Agent action | Replaces / reduces |
|-------|--------------|-------------------|
| B specialize | Optional cmd copy of `fenpod-agent.exe` to Program Files | No Go run; network usually down |
| C SetupComplete | `bootstrap --install-service` + catalog/setup tasks | Replaces interim PS SetupComplete chain |
| D FirstLogon | Idempotent `bootstrap` if service missing | Replaces FirstLogon PS setupcomplete hook |
| E steady | Service `run-service` | All host guest I/O via agent HTTP |

Full hook and script audit: **§12.1–§12.3** (unattend commands, cmd chain, `Run-SetupComplete.ps1` steps).

Markers (align with `deployment_hardening.verify_guest_setupcomplete`):

```text
C:\ProgramData\FenpodAgent\logs\bootstrap.log
C:\ProgramData\FenpodAgent\ready.json
C:\Provisioning\fenpod\setupcomplete.ok          # existing; may mirror agent ready
```

Host `create-vm` / `automate` waits on **`GET /v1/health`** via NAT (and artifact progress).

### 7.5 Provisioning ISO payload

Extend `build_provisioning_iso.py` / install USB staging:

```text
provisioning stick/
  fenpod-agent.exe
  config.json                   # profile: setup | runtime
  token.txt
  fenpod-agent-bootstrap.cmd    # optional short SetupComplete launcher
```

**Setup profile example:**

```json
{
  "profile": "setup",
  "listen": "127.0.0.1:8080",
  "workdir": "C:\\ProgramData\\FenpodAgent",
  "tokenFile": "C:\\ProgramData\\FenpodAgent\\token",
  "artifactHttpBase": "http://10.0.2.2:18765",
  "progressUrl": "http://10.0.2.2:18765/fenpod/progress/guest-to-host",
  "rawExecEnabled": false,
  "scriptExecutionEnabled": false,
  "allowedTasks": ["windows.registry-set", "windows.install-msi", "artifact.fetch", "fenpod.catalog-package"],
  "defaultTimeoutSeconds": 3600,
  "logLevel": "debug"
}
```

After SetupComplete, bootstrap may rewrite to `"profile": "runtime"`. Token stays constant so host auth is stable mid-install.

### 7.6 Privilege and reboot model

The agent is **fully privileged by design** for disposable lab/dev VMs — SYSTEM / `LocalSystem` scope for all automation.

| Context | Account | Required capability |
|---------|---------|---------------------|
| SetupComplete bootstrap | **SYSTEM** | HKLM registry, service create, MSI silent install, firewall rules |
| Windows service (steady) | **`LocalSystem`** | Same — full machine scope, no UAC elevation prompts |
| Debug UI + API | Same process | Read all agent logs/jobs; tail Fenpod guest logs the agent knows about |

**Default service install:**

```cmd
fenpod-agent install-service --service-name FenpodAgent --account LocalSystem
```

Config field `"serviceAccount": "LocalSystem"` (default). Do **not** down-scope to `LocalService`/`NetworkService` in v0.x — catalog and setup tasks need full OS integration.

**Implications (intentional for Fenpod VMs):**

- Write `HKLM` (UAC policy, RDP, virtio-related keys).
- Install/start/stop arbitrary Windows services (including self).
- Run `msiexec` / elevated installers silently during SetupComplete.
- Read diagnostics under `C:\ProgramData\fenpod\`, `C:\Provisioning\fenpod\`, and agent workdir.

**Not in scope for v0.x:** split low-priv HTTP + SYSTEM helper **services** (§14) — defer unless deploying outside trusted lab VMs.

**Catalog reboot:** agent reboot marker + host polls `/v1/ready` (§10.4).

Windows support: Windows 10/11 x64 and ARM64, Server 2016+.

### 7.7 Agent bootstrap (provisioning ISO)

The agent is **always** installed from the **provisioning ISO / install USB** — never downloaded over WinRM, never optional.

```text
  provisioning stick: fenpod-agent.exe, config.json, token.txt
        → specialize copy to C:\Provisioning\fenpod\
        → SetupComplete.cmd: fenpod-agent bootstrap --install-service
        → LocalSystem service on 127.0.0.1:8080
        → host polls GET /v1/health via NAT :18080
```

**Build requirements:**

1. `build_provisioning_iso.py` stages agent artifacts; `validate_provisioning_staging()` **fails** if they are missing.
2. `Stage-FenpodProvisioning.ps1` `$copyNames` includes agent files (specialize is copy-only; no Go run until SetupComplete).
3. `SetupComplete.cmd` invokes the native binary only — **delete** `Run-SetupComplete.ps1` from the shipping ISO.
4. Host stores token sidecar at ISO build (e.g. `.fenpod/<vm>/agent-token.txt`).
5. `standard_nat_rules()` includes **`fenpod-agent` `18080→8080`** — **no** `:5985` rule.

**FirstLogon hooks** call the same `fenpod-agent bootstrap` (idempotent), not PowerShell.


---

## 8. Networking and NAT

Agent listens **`127.0.0.1:8080`** by default (not `0.0.0.0` unless opt-in).

QEMU slirp + NAT forwards (`drivers/network/nat_ports.py`):

| Rule | Host | Guest | Notes |
|------|------|-------|-------|
| validator | :34228 | :34228 | existing |
| rdp | :3389 | :3389 | human desktop debug (optional) |
| **fenpod-agent** | **:18080** | **:8080** | **required** — sole guest control plane |

Host calls `http://127.0.0.1:18080/v1/…` with bearer token. Guest agent calls `http://10.0.2.2:18765/…` (env: `FENPOD_ARTIFACT_HTTP_*`).

Security: token auth on all mutating agent endpoints; narrow firewall rules if any; never expose agent to LAN/internet by default.

---

## 9. Guest agent HTTP API

Base path: `/v1`

```text
GET    /v1/health
GET    /v1/info
PUT    /v1/files/{path}
GET    /v1/files/{path}
DELETE /v1/files/{path}
POST   /v1/jobs
GET    /v1/jobs/{id}
GET    /v1/jobs/{id}/stdout
GET    /v1/jobs/{id}/stderr
POST   /v1/jobs/{id}/cancel
POST   /v1/tasks/{taskType}
POST   /v1/reboot
GET    /v1/ready
```

Auth: `Authorization: Bearer <token>` (≥256 bits; constant-time compare; token file on guest).

`/v1/info` exposes agent version, OS/arch, and capability flags (`exec`, `registry`, `serviceControl`, …).

File API: path traversal prevention, workdir jail, atomic upload via `.tmp` rename, optional SHA-256 verify.

### 9.1 JSON API summary

Machine clients (Python orchestrator) use `/v1/…` with `Authorization: Bearer <token>`.

### 9.2 Debug web UI (required)

A **basic HTML UI** served by the same `net/http` listener — no Node, IIS, or WebView runtime. Static assets embedded with `go:embed` (pure Go, CGO-free).

**Operator access (QEMU):** open in host browser:

```text
http://127.0.0.1:18080/ui/
```

NAT forwards to guest `127.0.0.1:8080`. Same bearer token as the API (see §9.3).

**Purpose:** replace ad-hoc log spelunking when install or catalog apply fails. Especially valuable during **SetupComplete** and first **apply --guest** when the TUI shows only summary errors.

**v0.1 pages (server-rendered HTML or minimal embedded JS — no SPA framework):**

| Route | Content |
|-------|---------|
| `GET /ui/` | Dashboard: agent version, profile, uptime, `/v1/ready`, privilege (`LocalSystem`), listen addr |
| `GET /ui/jobs` | Job list (id, status, exit code, started/finished, task type) |
| `GET /ui/jobs/{id}` | Job detail: progress, stdout/stderr tails (auto-refresh optional), request JSON |
| `GET /ui/logs` | Index of known log paths with tail preview |
| `GET /ui/logs/view?path=…` | Full tail of one log (allowlisted paths only) |
| `GET /ui/provision` | SetupComplete / Fenpod markers: `ready.json`, `bootstrap.log`, `C:\Provisioning\fenpod\setupcomplete.log`, `setupcomplete.ok`, `C:\ProgramData\fenpod\logs\*` |
| `GET /ui/progress` | Recent guest→host progress events (from agent buffer or tail of posted JSONL mirror) |
| `GET /ui/system` | OS version/arch, service status, disk space, key env, artifact HTTP reachability probe |

**Allowlisted log/marker paths** (configurable, default set aligned with `guest_diagnostics.py` and §7.4):

```text
C:\ProgramData\FenpodAgent\logs\
C:\ProgramData\FenpodAgent\ready.json
C:\ProgramData\fenpod\logs\
C:\Provisioning\fenpod\setupcomplete.log
C:\Provisioning\fenpod\setupcomplete.ok
```

UI must **reject** arbitrary filesystem paths (same jail discipline as file API).

**Implementation notes:**

- Prefer **server-rendered HTML** templates (`html/template` stdlib) for v0.1 — testable without a browser engine.
- Optional **HTMX**-style fragment refresh later; still embed static bytes, no CDN.
- Link from dashboard to raw JSON (`/v1/info`, `/v1/jobs/{id}`) for copy/paste into host logs.
- On job failure, surface **last 50 stderr lines** prominently (observability-first rule).

**Host integration:** `fenpod` CLI may print UI URL on guest failures:

```text
Guest debug UI: http://127.0.0.1:18080/ui/  (token in .fenpod/<vm>/agent-token.txt)
```

### 9.3 UI authentication

Same token as API. Browser-friendly options (pick one for v0.1):

1. **Query param** `?token=…` on first `/ui/` load → set **HttpOnly** cookie for subsequent navigation (lab VMs only).
2. **HTTP Basic** with fixed username `fenpod` and token as password.
3. **Manual header** — document `curl -H "Authorization: Bearer …"` for `/ui/` (fallback).

Default: (1) or (2) so operators are not fighting browser DevTools during install debug.

Mutating actions from UI (cancel job, trigger reboot) require POST + CSRF token or separate confirm page — read-only dashboard is sufficient for v0.1; job cancel in v0.2.

---

## 10. Files, jobs, tasks, progress

### 10.1 Jobs (async)

```text
POST /v1/jobs → job id
GET  /v1/jobs/{id} → status, exitCode, progress
GET  /v1/jobs/{id}/stdout|stderr
```

Statuses: `queued`, `running`, `complete`, `failed`, `cancelled`, `timeout`, `unknown`.

Raw job example (vendor tool only — not guest orchestration):

```json
{
  "command": {
    "executable": "msiexec.exe",
    "args": ["/i", "package.msi", "/quiet", "/norestart"]
  },
  "workingDirectory": "workspace",
  "timeoutSeconds": 1800
}
```

### 10.2 Structured tasks (target state)

Three levels:

1. **Raw exec** — vendor executables only (`msiexec`, `winget`, …).
2. **Generic** — `extract-zip`, `checksum`, `wait-for-port`, `artifact.fetch`, …
3. **Windows** — `windows.install-msi`, `windows.registry-set`, `windows.service-status`, `fenpod.catalog-package`, …

Registry task example:

```json
{
  "type": "windows.registry-set",
  "hive": "HKLM",
  "path": "SOFTWARE\\Fenpod",
  "name": "InstallDir",
  "value": "C:\\ProgramData\\FenpodAgent",
  "valueType": "String"
}
```

Shelling out to `msiexec.exe`, `reg.exe`, `sc.exe` is acceptable early; prefer direct APIs via `x/sys` where reliability gains are clear.

### 10.3 Progress

**Primary (Fenpod integration):** agent POSTs `ProgressEvent` JSON to artifact HTTP (§4.1).

**Secondary (raw jobs):** stdout markers:

```text
::progress percent=50 message="Installing"
```

Optional per-job `status.json` in job directory, exposed via `GET /v1/jobs/{id}`.

### 10.4 Reboot protocol

```text
POST /v1/reboot → agent marks pending reboot → reboot
Host waits for VM cycle → GET /v1/ready
```

Marker under `C:\ProgramData\FenpodAgent\reboot\` may reference `continueJob`.

---

## 11. Guest orchestration model (Go tasks only)

All guest-side work flows through **`fenpod-agent`**:

```text
Host (Python)  --HTTP-->  fenpod-agent  --subprocess/API-->  Windows (msiexec, reg, services, …)
                artifact HTTP (guest pull) for bulk read-only assets
```

**Structured tasks** (preferred): `POST /v1/tasks/{type}` — catalog, registry, MSI, zip, reboot, provision check.

**Raw jobs** (narrow): `POST /v1/jobs` for vendor executables only (`msiexec`, `winget`, project-specific `.exe`). **Not** for running PowerShell orchestration scripts.

**Delete from repo:** all `windows-vm` guest orchestration `.ps1` files, `winrm_backend.py`, pywinrm dependency, diagnostics PS bundle on ISO.

Each task needs **failure-mode tests** with actionable error text (observability-first rule).

**Inventory:** §12 maps interim files to Go tasks and deletion.


---

## 12. Unattend hooks, repo cleanup inventory, task mapping

This section lists **interim repo artifacts to remove** and maps them to **agent tasks**. Sources: `drivers/unattend/hooks.py`, `windows-vm/templates/win_nt6_unattended.xml`, `build_provisioning_iso.py`, `diagnostics.manifest.json`, `executor/guest_convergence.py`, and project packages.

**Counts (repo snapshot):**

| Category | Count | Agent scope |
|----------|------:|-------------|
| Unattend XML / reg / cmd hooks (injected) | 15+ commands | **Keep** reg/cmd hooks; agent at SetupComplete |
| `.cmd` launchers on provisioning stick | 4 | Shrink to `SetupComplete.cmd` + optional `fenpod-agent-bootstrap.cmd` |
| Interim `.ps1` scripts | 20 | **Delete** — logic in Go tasks (§12.6) |
| `windows-vm/lib` + `recipes` libraries | 7 | Port logic into Go tasks; delete when callers gone |
| Project / Sumex overlay scripts | 8+ | Catalog `guest_script` / `post_script` → agent tasks or raw jobs |
| Host CI PS parse helper | 1 (`Parse-CheckFile.ps1`) | Host-only; optional rewrite to Go later |

### 12.1 Unattend XML and cmd hooks (`hooks.py`)

Windows Setup runs these **before** the agent HTTP listener is up. Most are `reg.exe` / `cmd.exe` one-liners (Path ≤ 259 chars). The agent does **not** run in WinPE (phase A) or specialize copy (phase B) in v0.x.

| Pass | Order / trigger | Command | Privilege | Shipping |
|------|-----------------|-----------------|-----------|------------|
| **windowsPE** | RunSynchronous | `reg.exe ADD HKLM\SYSTEM\Setup\Status\ChildCompletion … setup.exe=3` | SYSTEM | **Keep** — prevents reboot loop |
| **windowsPE** | RunAsynchronous 1–5 | LabConfig bypass (CPU, RAM, SecureBoot, Storage, TPM) | SYSTEM | **Keep** — template + inject |
| **specialize** | RunSynchronous 1 | ChildCompletion (same as WinPE) | SYSTEM | **Keep** |
| **specialize** | RunSynchronous 2 | `cmd.exe /c for %d in (D E F …) @if exist %d:\fenpod-stage.cmd call …` | Elevated admin | **Keep cmd**; extend `Stage-FenpodProvisioning.ps1` copy list to include `fenpod-agent.exe`, `config.json`, `token.txt` |
| **specialize** | RunSynchronous 3 | `reg.exe ADD … Terminal Server /v fDenyTSConnections /d 0` | SYSTEM | **Agent task** `windows.registry-set` during bootstrap **or keep reg** |
| **specialize** | Component | `TerminalServices-LocalSessionManager` → `fDenyTSConnections=false` | SYSTEM | **Keep** component XML |
| **oobeSystem** | RunSynchronous (injected) | ChildCompletion in Setup component | SYSTEM | **Keep** |
| **oobeSystem** | FirstLogon (bundled) | `reg.exe add … NewNetworkWindowOff` (patched to include `/f`) | Interactive admin | **Keep** |
| **oobeSystem** | FirstLogon (injected) | Retry `fenpod-stage.cmd` if marker missing | Interactive admin | **Keep** (idempotent re-stage) |
| **oobeSystem** | FirstLogon (injected) | setupcomplete hook | Interactive admin | **`fenpod-agent bootstrap`** (idempotent) |
| **oobeSystem** | FirstLogon (injected) | `fenpod-enable-rdp.cmd` (on disk or install USB) | Interactive admin | **Agent task** `fenpod.enable-rdp` or keep cmd |

**Delete:** `hooks.winrm_setupcomplete_powershell()` and all WinRM bootstrap code.

### 12.2 Cmd launchers and `SetupComplete.cmd`

| File | Invoked by | Role | Shipping |
|------|------------|---------------|-------------------|
| `fenpod-stage.cmd` | specialize + FirstLogon | Invokes `fenpod-agent stage` or copy script | **Keep** |
| `fenpod-agent stage` | `fenpod-stage.cmd` | Copy ISO payload → `C:\Provisioning\fenpod`, install `SetupComplete.cmd` | **Native** — replace interim PS stage script |
| `SetupComplete.cmd` | Windows Setup (SYSTEM) | Launch agent | `fenpod-agent bootstrap --install-service` |
| `fenpod-enable-rdp.cmd` | FirstLogon | — | **Delete** — `fenpod.enable-rdp` in bootstrap |
| `fenpod-guest-tools.cmd` | — | — | **Delete** — `fenpod guest-probe` uses agent API |

### 12.3 Agent bootstrap tasks (SetupComplete, phase C)

Implemented inside **`fenpod-agent bootstrap`** (replaces interim `Run-SetupComplete.ps1`).

| Step | What it does | Key dependencies | Agent task / API |
|------|--------------|------------------|------------------|-------|
| 1 | Skip if already ready | Markers | Idempotent bootstrap |
| 2 | UAC dev policy | `.reg` on ISO | `windows.registry-import` |
| 3 | Script seed to ProgramData | — | **Not shipped** — no PS seed |
| 4 | Diagnostics index | allowlist config | Agent `/ui/logs` allowlist in `config.json` |
| 5 | Initial catalog | `catalog-plan-initial.json` | `fenpod.catalog-plan` task; agent reboot protocol |
| 5b | Legacy install-manifest | — | **Not shipped** — use catalog-plan JSON only |
| 6 | Record installed package IDs | JSON | Agent marker / job result |
| 7 | Virtio drivers | driver tree on ISO | `fenpod.install-virtio-drivers` |
| 8 | QEMU guest agent tune | qemu-ga | `windows.service-tune` |
| 9 | Remote Desktop (dev) | — | `fenpod.enable-rdp` |
| 10 | Completion markers | — | `ready.json` + `bootstrap.log` |

### 12.4 Provisioning ISO staged artifacts (`build_provisioning_iso.py`)

Shipping provisioning ISO / install USB contents:

| Staged path | Source | Still needed with agent? |
|-------------|--------|--------------------------|
| `.fenpod-provisioning` marker | generated | Yes (stage trigger) |
| `fenpod-provisioning.json` | `write_specialize_stage_scripts` | Yes |
| `fenpod-stage.cmd`, `Stage-FenpodProvisioning.ps1` | hooks | Yes (phase B) |
| `SetupComplete.cmd` | build | Invokes `fenpod-agent bootstrap` only |
| `policy\uac-dev-never-notify.reg` | `write_uac_policy_to_staging` | Yes until registry task |
| `lib/powershell/` | — | **Not shipped** |
| `scripts/*.ps1` (catalog) | — | **Not shipped** — host POSTs plan JSON to agent |

| `diagnostics.manifest.json` | — | **Not shipped** — `/ui/logs` allowlist in agent config |
| `catalog/catalog-plan-initial.json`, `catalog-plan-additional.json` | catalog split | Yes (data); executor moves to agent |
| `payload/bin/*`, `fenpod-qemu-virtio-guest/` | catalog + virtio | Yes (binaries); agent installs |
| **`fenpod-agent.exe`, `config.json`, `token.txt`** | CI build | **Required** |

**Host-only (never on guest):** `build_provisioning_iso.py`, `repack_install_iso.py`, template render — no agent change.

### 12.5 PowerShell libraries (dot-sourced, not direct entry points)

| Library | Used by | Core logic to port |
|---------|---------|-------------------|
| `Fenpod-UnattendedInstall.ps1` | Apply-CatalogPackage, Install-FenpodCatalogPlan, Install-GuestUrlCatalog, Run-SetupComplete fallback | Provider dispatch: winget, choco, scoop, exe, msi, zip; exit 301 reboot; MSI idle wait |
| `Fenpod-Progress.ps1` | All catalog / URL scripts | **Delete** — agent POSTs `ProgressEvent` JSON |
| `Write-FenpodProgress.ps1` | Staged for guest; thin wrapper | **Delete** |
| `FenpodDevHelpers.ps1` | Check-GuestProvision, UAC scripts, SetupComplete fallback | UAC registry, VC++/ACE probes → `fenpod.guest-provision-check` task |
| `Fenpod-SetupLog.ps1` | Stage-FenpodProvisioning, Run-SetupComplete | Logging → agent `bootstrap.log` + `/ui/logs` |
| `Fenpod-QemuGuestIntegration.ps1` | Run-SetupComplete | qemu-ga service defaults → service task |
| `Fenpod-ServiceOps.ps1` | Invoke-FenpodGuestService.ps1 | SCM list/status/start/stop → `windows.service-*` tasks |
| `Fenpod-RecipeCommon.ps1` | recipes/*.ps1 | Shared recipe helpers → host-side or agent tasks |

### 12.6 Entry-point scripts — full `windows-vm/` inventory

| Interim script (delete) | Was invoked by | Host caller | Agent task / action |
|--------|--------------|----------------------|-------------------|
| `Run-SetupComplete.ps1` | SetupComplete SYSTEM | Unattend → `SetupComplete.cmd` | **Delete** — `fenpod-agent bootstrap` (§12.3) |
| `Stage-FenpodProvisioning.ps1` | specialize / FirstLogon | `fenpod-stage.cmd` | **Delete** — `fenpod-agent stage` |
| `Install-FenpodCatalogPlan.ps1` | SetupComplete + `apply --guest` | `guest_convergence.py` | **Delete** — `POST /v1/tasks/fenpod.catalog-plan` |
| `Launch-FenpodCatalogPlan.ps1` | `apply --guest` (launcher) | `guest_convergence.py` | **Delete** — host posts plan + polls jobs |
| `Apply-CatalogPackage.ps1` | Per-package apply | `guest_convergence.py` | **Delete** — `POST /v1/tasks/fenpod.catalog-package` |
| `Install-GuestUrlCatalog.ps1` | `guest_url_catalog` provider | `guest_url_catalog.py` | `fenpod.guest-url-catalog` task (HTTP fetch + install) |
| `Apply-DevUacPolicy.ps1` | Guest apply (dev) | `guest_convergence.py` | `windows.registry-set` / import `.reg` |
| `Install-FenpodQemuVirtioGuest.ps1` | SetupComplete | Run-SetupComplete | `fenpod.install-virtio-drivers` |
| `Enable-FenpodRemoteDesktop.ps1` | SetupComplete, FirstLogon cmd | Run-SetupComplete, `fenpod-enable-rdp.cmd` | `fenpod.enable-rdp` |
| `Check-GuestProvision.ps1` | automate, check-guest, guest-tools | `guest_provision_verify.py`, Launch-FenpodGuestTools | `GET /v1/ready` + `fenpod.guest-provision-check` or host reads `/ui/provision` |
| `Test-FenpodGuestHostChannel.ps1` | guest-probe, Launch-FenpodGuestTools | `guest_diagnostics.py` | Agent self-check: artifact HTTP GET + progress POST |
| `Sync-FenpodHarnessDiagnostics.ps1` | Launch-FenpodGuestTools, guest bootstrap | `guest_diagnostics.py`, Launch-FenpodGuestTools | **Eliminated** — agent pulls from artifact HTTP natively |
| `Launch-FenpodGuestTools.ps1` | `fenpod guest-tools` | `guest_diagnostics.py` | Host CLI calls agent health + channel probe |
| `Tail-FenpodGuestLogs.ps1` | failure UX, RDP hint | `guest_logs.py`, `feedback.py` | `GET /ui/logs` + host `read_guest_file` via agent |
| `Write-FenpodProgress.ps1` | — | — | **Delete** — agent progress POST |
| `Invoke-FenpodGuestService.ps1` | service catalog steps | `guest_service.py` | `windows.service-*` tasks + JSON API |
| `Get-GuestSoftwareInventory.ps1` | inventory command | `guest_software_inventory.py` | `GET /v1/system` + `fenpod.software-inventory` |
| `set-uac-never-notify-dev.ps1` | manual dev fix | docs / error hints | Registry task (same as Apply-DevUacPolicy) |
| `recipes/Install-DotNetDevTools.ps1` | `fenpod recipe dotnet` | `guest_recipe.py` | Catalog entries or agent raw job → then Go recipe task |
| `recipes/Install-RustMsvcDevTools.ps1` | `fenpod recipe rust` | `guest_recipe.py` | Same |

### 12.7 Python orchestrator → script call graph

| Python module | Guest scripts invoked | After agent |
|---------------|----------------------|-------------|
| `executor/guest_convergence.py` | Apply-CatalogPackage, Install/Launch-FenpodCatalogPlan, Apply-DevUacPolicy | Agent task POST + job poll |
| `drivers/guest/guest_provision_verify.py` | Check-GuestProvision | Agent ready + provision check |
| `drivers/guest/guest_diagnostics.py` | Launch-FenpodGuestTools, Test-FenpodGuestHostChannel | Agent health + channel self-test |
| `drivers/guest/guest_service.py` | Invoke-FenpodGuestService | Service tasks |
| `drivers/guest/guest_software_inventory.py` | Get-GuestSoftwareInventory | Inventory task |
| `executor/guest_url_catalog.py` | Install-GuestUrlCatalog | URL catalog task |
| `guest_logs.py` | Tail-FenpodGuestLogs | Agent file API / UI |
| `guest_recipe.py` | recipes/*.ps1 | Agent jobs or catalog |
| `workflow_resume.py` | Check-GuestProvision | Same as provision verify |
| `automate.py` | via convergence + provision verify | Agent backend throughout |
| `build_provisioning_iso.py` | ISO build | Stage agent + catalog data only (no guest PS) |

### 12.8 Project and catalog overlays (outside `windows-vm/`)

These are **not** in the core 26-script count but run on guests via catalog `guest_script`, `post_script`, or manual docs:

| Path | Role | Agent approach |
|------|------|----------------|
| `packages/sumex-ref-env/provision-sumex-prerequisites.ps1` | VC++ x86/x64/ARM64 + ACE | Catalog exe/msi steps → agent install tasks; logic mirrors `FenpodDevHelpers` probes |
| `packages/sumex-ref-env/Install-SumexValidators.ps1` | Validator install | `guest_script` → agent job or dedicated task |
| `packages/sumex-ref-env/Download-SumexValidators.ps1` | Download helper | `artifact.fetch` + extract |
| `packages/sumex-ref-env/provision-tardoc.ps1` | Wrapper | Host/catalog only |
| `packages/sumex-ref-env/lib/powershell/SumexProvisionHelpers.ps1` | Shared Sumex lib | Port probes into `fenpod.guest-provision-check` extensions |
| `projects/sumex-validators-full/scripts/install-sumex-validators.ps1` | Project catalog | Agent job (`POST /v1/jobs`) until task exists |
| `projects/sumex-validators-full/scripts/start-sumex-rest-services.ps1` | Long-running services | Agent service tasks + `/ui/system` status |
| `projects/sumex-tardoc-reference/scripts/*` | Reference project | Same pattern |
| Catalog `post_script` (any project) | Per-package hook | Agent raw job with staged script from artifact HTTP |

**Rule:** new project scripts should be **catalog data** pointing at agent tasks, not new permanent PowerShell in `windows-vm/`.

### 12.9 Catalog provider → agent task mapping

| Catalog provider | Interim PS (delete) | Agent task |
|--------------------------------------------------|------------------|---------------------|
| `exe` | `Invoke-FenpodExeInstall` | `windows.install-exe` |
| `msi` | `Invoke-FenpodMsiInstall` | `windows.install-msi` |
| `zip` | Extract + inner exe/msi | `archive.extract` + install |
| `winget` | `winget install …` | `windows.winget-install` (raw job acceptable v0.2) |
| `choco` / `choco_bootstrap` | choco install / bootstrap PS | Raw job or `windows.choco-install` |
| `scoop` / `scoop_bootstrap` | scoop install / bootstrap | Raw job |
| `guest_script` | `guest_run_harness_script` + project `.ps1` | `POST /v1/jobs` with fetched script **or** named task |
| `guest_url_catalog` | Install-GuestUrlCatalog.ps1 | `fenpod.guest-url-catalog` |
| Catalog `post_script` | Per-package hook copied to guest | Agent raw job with artifact-fetched script |
| Service install (via catalog metadata) | Invoke-FenpodGuestService.ps1 | `windows.service-install` |

### 12.10 Repo cleanup checklist

**Execute only after §18.2 Agent VM validation gate passes** — not incrementally during agent development.

| Delete / replace | Replacement |
|------------------|-------------|
| `winrm_backend.py`, pywinrm, NAT `:5985` | `AgentGuestExecBackend` only |
| `Run-SetupComplete.ps1`, catalog PS scripts on ISO | `fenpod-agent bootstrap` + tasks |
| `windows-vm/scripts/*.ps1` (orchestration) | Go tasks in `packages/fenpod-agent` |
| `guest_run_harness_script`, `run_ps` paths | Agent HTTP client |
| `Sync-FenpodHarnessDiagnostics.ps1` | Agent native artifact fetch |
| `Check-GuestProvision.ps1` | `fenpod.guest-provision-check` task |
| Duplicate guest waits | `wait_for_guest_automation_ready()` (§21.5) |


---

## 13. Python orchestrator integration

### 13.1 `AgentGuestExecBackend` (sole guest exec at release)

```python
GuestExecKind = Literal["agent"]

class AgentGuestExecBackend:
    kind = "agent"

    def ping(self, *, timeout_s: float = 5.0) -> bool: ...
    def copy_to_guest(self, host_path: Path, guest_path: str) -> None: ...
    def read_guest_file(self, guest_path: str) -> str: ...
    def post_task(self, task_type: str, body: dict) -> str: ...  # job id
    def wait_job(self, job_id: str, *, timeout_s: float) -> JobResult: ...
```

**At release:** `AgentGuestExecBackend` is the only backend.

**During implementation:** keep `WinRmGuestExecBackend` until §18.2 gate passes; use `FENPOD_GUEST_EXEC=agent` for validation runs only.

**Delete at cutover (§18.3):** `WinRmGuestExecBackend`, `FENPOD_GUEST_EXEC`, pywinrm, `guest_run_harness_script`, `run_ps`.

Implementation:

- `ping` → `GET http://127.0.0.1:18080/v1/health`
- `copy_to_guest` → `PUT /v1/files/…` or agent `artifact.fetch`
- `read_guest_file` → `GET /v1/files/…`
- Catalog apply → `POST /v1/tasks/fenpod.catalog-plan` / `fenpod.catalog-package`

### 13.2 Orchestrator implementation sequence

**Before cutover (legacy stays):**

1. Add `packages/fenpod-agent/`; stage binary on provisioning ISO **alongside** interim PS (do not remove PS from ISO yet).
2. Implement `AgentGuestExecBackend` + httptest mock; keep `WinRmGuestExecBackend` in tree.
3. Add NAT rule `fenpod-agent` (`18080→8080`); **keep** WinRM `:5985` until §18.2 gate passes.
4. Add `wait_for_guest_automation_ready()`; wire to agent when `FENPOD_GUEST_EXEC=agent` (validation only).
5. Run **§18.2 validation gate** on QEMU scratch install — agent path must pass end-to-end.

**After validation gate (cutover + delete):**

6. Switch default guest exec to agent; replace `guest_convergence.py` WinRM paths with agent task POST + job poll.
7. Replace `automate` / `prepare` waits to use agent readiness by default.
8. Remove WinRM NAT rule; shrink provisioning ISO (drop guest orchestration `.ps1`).
9. **Delete** `winrm_backend.py`, `FENPOD_GUEST_EXEC`, pywinrm, and PS orchestration scripts (§12.10).

Shared JSON schemas: optional `packages/fenpod-protocol/` or JSON Schema files for Go + Python tests.

---

## 14. Privilege model and Windows platform features

### 14.1 Full privilege requirement

Fenpod guest VMs are **automation targets**, not multi-tenant servers. The agent must run with **maximum local privilege** so setup and catalog tasks never fail due to UAC or ACL gaps.

**Mandatory defaults:**

```json
{
  "serviceAccount": "LocalSystem",
  "privilegeProfile": "full"
}
```

`privilegeProfile: full` means:

- Service runs as **`LocalSystem`** (not a custom gMSA, not `LocalService`).
- Bootstrap during SetupComplete runs as **SYSTEM** (inherited from setup).
- Agent may modify **HKLM**, install **machine-wide** MSI/exe, create **Windows services**, and open **inbound firewall rules** scoped to loopback/NAT (port 8080 path).
- Agent may read **all allowlisted diagnostic logs** for the debug UI without impersonating the interactive user.

**Explicit non-goals for v0.x:** running the HTTP listener as a low-privilege account while elevating per task adds complexity without benefit for QEMU lab workflows. Revisit only for hardened non-lab deployments.

### 14.2 Windows APIs and tasks

Use stdlib + `golang.org/x/sys/windows` (§5.3).

**Registry tasks:** HKLM/HKCU; validate paths; audit-log every HKLM write; types String/ExpandString/MultiString/DWORD/QWORD/Binary.

**Service tasks:** install/uninstall/start/stop/restart/status; agent self-install via CLI as LocalSystem.

**Installers:** `msiexec`, silent exe, zip extract — all run from SYSTEM service context during apply.

**API vs shell:** direct registry/service APIs preferred; `msiexec`, `reg`, `sc`, `netsh` acceptable in early tasks.

### 14.3 Privilege self-check

`GET /v1/info` and **`GET /ui/system`** must report:

```json
{
  "privilege": {
    "profile": "full",
    "serviceAccount": "LocalSystem",
    "isElevated": true,
    "canWriteHklm": true
  }
}
```

If the agent detects it is not running with expected privilege (misconfigured service account), `/v1/ready` returns **503** with actionable message — host automation should fail loud.

---

## 15. Security, hardening, and signing

Agent behavior resembles admin tooling (SYSTEM service, listener, file/exec/registry ops) — design for transparency, not evasion.

**Hardening:** configurable `rawExecEnabled` / `scriptExecutionEnabled`; `allowedExecutables`; `allowedWorkingDirectories`; job audit JSON; upload size limits; path validation; **UI log view restricted to allowlisted paths** (§9.2).

**Debug UI exposure:** same NAT/token boundary as API — not exposed to LAN. Token-in-query/cookie is acceptable for lab VMs; document risk if `listen` is ever widened to `0.0.0.0`.

**Defender posture:** Authenticode signing; stable version resources (`ProductName: Fenpod Agent`); predictable paths under `Program Files` / `ProgramData`; no packing/obfuscation; full job logs.

**Release pipeline:** test → `CGO_ENABLED=0` build amd64/arm64 → embed version metadata → sign → verify → publish single `.exe` + config templates.

Unsigned builds OK in disposable lab VMs; release artifacts signed.

---

## 16. Repository layout and release pipeline

```text
windows-vm-harness/
  packages/
    fenpod-orchestrator/          # Python manager (existing)
    fenpod-agent/                 # Go guest agent (new)
      go.mod
      cmd/fenpod-agent/main.go
      internal/
        protocol/                 # health, files, jobs, tasks
        agent/                    # server, auth, config, progress, ui handlers
        agent/ui/                 # embed templates + static; html/template
        tasks/generic/            # zip, checksum, wait, fetch
        tasks/windows/            # msi, registry, services, reboot
        platform/windows/         # build-tag windows/*.go
      testdata/
    fenpod-protocol/              # optional shared schemas
```

Platform files use `//go:build windows`. No separate manager binary in Go — Python orchestrator is the manager.

---

## 17. Testing strategy

**macOS/Linux (no VM):** protocol validation, path normalization, traversal tests, job lifecycle, progress JSON, **`/ui/` HTML smoke tests** (template render, allowlist enforcement), `httptest` handlers, `CommandSpec` builders, `CGO_ENABLED=0` cross-compile.

**Windows CI runners:** registry/service/process/MSI integration tests where feasible.

**QEMU integration (required before legacy delete — §18.2):** scratch install → agent bootstrap → `/v1/health` → artifact fetch → job → progress on artifact HTTP → reboot → `/v1/ready` → catalog apply without `Apply-CatalogPackage.ps1`. Run with `FENPOD_GUEST_EXEC=agent` while WinRM code remains in the repo.

**Python:** mock agent backend tests; `test_artifact_server.py` unchanged; agent client tests.

---

## 18. Implementation build order

Ship the **complete** agent architecture at release — not a permanent WinRM-compatible product. During implementation, **validate on a real VM first**, then cut over and delete legacy in one controlled step (§18.3).

```text
  Build agent + opt-in backend          VM validation gate (§18.2)
         │                                        │
         └──────── legacy WinRM/PS still works ───┘
                              │
                    gate passes on QEMU scratch
                              │
              cutover: agent default + delete legacy (§18.3)
```

### 18.1 Build steps

| Step | Deliverable | Legacy code | Proof |
|------|-------------|-------------|-------|
| **1** | `fenpod-agent` v0.1: `/v1`, `/ui`, service, artifact POST | **Keep** WinRM/PS | Go unit tests; PE check |
| **2** | Stage agent on provisioning ISO; `bootstrap` + `stage` subcommands | **Keep** SetupComplete PS path on ISO | Manual: files land on guest |
| **3** | `AgentGuestExecBackend`, NAT `18080`, `wait_for_guest_automation_ready()` | **Keep** WinRM backend + `:5985` NAT | Python httptest; mock agent |
| **4** | Catalog tasks (exe/msi/zip/plan), progress POST, file API | **Keep** PS catalog scripts | §18.2 gate on QEMU |
| **5** | **Cutover + delete** WinRM/PS orchestration; drop pywinrm | **Delete** per §12.10 | CI without pywinrm; scratch e2e agent-only |
| **6** | Provision check, URL catalog, guest_script as agent jobs | — | Project e2e (sumex) |

Aligns with agent milestones §19.1 and orchestrator work §21.10.

### 18.2 Agent VM validation gate (required before PS deletion)

Do **not** remove guest orchestration `.ps1` until **every** row below passes on a **QEMU scratch install** (`projects/test` or equivalent) with structured tasks enabled. **WinRM is already gone** — this gate unlocks §18.3 PowerShell deletion only.

| # | Check | How to verify |
|---|--------|----------------|
| G1 | Agent artifacts on provisioning ISO | ISO listing includes `fenpod-agent.exe`, `config.json`, `token.txt` |
| G2 | Stage copy (specialize) | `C:\Provisioning\fenpod\fenpod-agent.exe` exists before SetupComplete |
| G3 | Bootstrap as SYSTEM | `fenpod-agent bootstrap --install-service` completes; Windows service **Running** |
| G4 | NAT + health | Host `GET http://127.0.0.1:18080/v1/health` returns 200 with bearer token |
| G5 | Debug UI | Browser `http://127.0.0.1:18080/ui/` loads (token); dashboard shows service + privilege |
| G6 | File API | Host `PUT` + `GET` a test file via agent API |
| G7 | Artifact HTTP | Guest agent fetches from `http://10.0.2.2:18765/harness/…` |
| G8 | Progress | Agent POSTs `ProgressEvent` JSONL; host TUI/progress bar updates |
| G9 | Async job | `POST /v1/jobs` runs and completes; `/ui/jobs/{id}` shows stdout/stderr |
| G10 | Structured task | At least one task works (e.g. `windows.registry-set` or `windows.install-exe`) |
| G11 | Catalog plan | `POST /v1/tasks/fenpod.catalog-plan` installs ≥1 package from resolved plan |
| G12 | Ready markers | `ready.json` + provision-check equivalent to today's `Check-GuestProvision` |
| G13 | Install handoff | `automate` wait succeeds with **agent health** (`/v1/health` + ready) |
| G14 | Failure UX | Induced failure prints `/ui/` URL and guest log tail in `failure_report` |

**Gate command:**

```bash
FENPOD_AGENT_USE_TASKS=1 FENPOD_AGENT_TASKS_FALLBACK=0 \
  ./scripts/e2e-agent-qemu-local.sh --from-scratch --apply-guest
```

**While the gate is open:** keep agent-only CI/offline suites green; keep PS scripts in-tree; do not delete them until evidence is signed.

Record gate evidence (paste `/v1/info`, `/ui/provision` screenshot or JSON, job id, `.cache/fenpod/agent-gate-evidence/`) when signing §18.2.

### 18.3 Cutover checklist (PS deletion — after §18.2)

**Already done:** WinRM backend, `pywinrm`, NAT `:5985`, agent-only factory.

Execute remaining items in a **single PR or short PR series** after the gate passes:

1. Confirm `SetupComplete.cmd` → `fenpod-agent bootstrap` only; drop PS orchestration from ISO staging.
2. Delete guest orchestration `.ps1` (§12.10) and any unused fallback wiring.
3. Run scratch e2e agent-only (strict fallback off).
4. Update docs / CI that still mention PS harness as required.

**Rollback:** revert cutover PR; WinRM/PS remains in git history on `main` from the checkpoint commit before step 5.


---

## 19. Milestones, configuration, CLI

### 19.1 Agent milestones

| Version | Deliverables |
|---------|--------------|
| **v0.1** | `serve`, `/v1/*` API, **debug UI** (`/ui/` dashboard, jobs, log tails, provision markers), token auth, file API, async jobs, artifact HTTP POST, **LocalSystem** service, amd64/arm64 builds |
| **v0.2** | `bootstrap` + `stage`, Windows service, SetupComplete config profile, reboot/ready |
| **v0.3** | Structured tasks: zip, checksum, wait, MSI, registry, service |
| **v0.4** | Signing pipeline, allowed executables, audit hardening |
| **v0.5** | Linux guest foundation (optional) |

### 19.2 CLI summary

```text
fenpod-agent version
fenpod-agent bootstrap --config … [--install-service --service-name FenpodAgent]
fenpod-agent serve --config …
fenpod-agent install-service / uninstall-service / run-service
```

---

## 20. Design decisions and implementation starter

### 20.1 Resolved decisions

| Topic | Decision |
|-------|----------|
| Repository | Monorepo: `packages/fenpod-agent/` inside `windows-vm-harness` |
| Manager | Python `fenpod-orchestrator` — no Go manager binary |
| HTTP router | `net/http` only (v0.1) |
| Go dependencies | Stdlib + `golang.org/x/sys` only unless approved; **CGO_ENABLED=0 mandatory** |
| Progress | Reuse artifact HTTP `ProgressEvent` JSONL; stdout markers for raw jobs |
| Install inject | Provisioning ISO + `bootstrap --install-service` |
| Service model | `LocalSystem` Windows service; cmd acceptable for bootstrap |
| Architectures | Cross-compile windows/amd64 + windows/arm64; ISO picks arch |
| Guest orchestration | Go tasks only; §12 cleanup |
| Artifact server | Keep `artifact_server.py`; agent complements it |
| Guest footprint | `fenpod-agent.exe` + `config.json` + `token.txt` |
| Provisioning shape | **Single EXE**, lifecycle modes (`stage` / `bootstrap` / `serve` / service); not two Go binaries (§7.2) |
| Earliest agent hook | **SetupComplete (SYSTEM)**; specialize = copy-only; artifact HTTP once NetKVM up (§7.1) |
| Privilege | **`LocalSystem` / SYSTEM**, `privilegeProfile: full` — no down-scope in v0.x (§14) |
| Operator debug | **Embedded HTTP UI** at `/ui/` via NAT; allowlisted logs/markers (§9.2) |
| Guest exec | **Agent HTTP only** — no WinRM, no pywinrm, no dual backend |

### 20.2 Open for implementation PRs

Version resources in PE builds; Authenticode CI wiring; job persistence across reboot; detailed QEMU integration test harness; Defender false-positive playbook.

### 20.3 Implementation starter prompt

```text
Implement fenpod-agent v0.1 in packages/fenpod-agent/ (windows-vm-harness monorepo).

Guest ships: fenpod-agent.exe + config.json + token.txt only.
CGO_ENABLED=0 mandatory; golang.org/x/sys only unless approved; net/http router.

HTTP /v1: health, info, token auth, files, async jobs, task hook points.
Debug UI: /ui/ dashboard (jobs, log tails, provision markers) — html/template + go:embed, token-gated.
Service: LocalSystem, privilegeProfile full; /v1/info reports privilege self-check.
Integrate with host artifact HTTP at http://10.0.2.2:18765:
  - GET /harness/, /workspace/, /fenpod/catalog-staging/
  - POST /fenpod/progress/guest-to-host (ProgressEvent schema from progress/channel.py)
  - Poll host-to-guest.json via artifact GET

Listen 127.0.0.1:8080; host via QEMU NAT localhost:18080.
bootstrap + install-service; binary on provisioning ISO.

Follow-up Python PR (phase 1 — validation): AgentGuestExecBackend + FENPOD_GUEST_EXEC=agent opt-in; NAT 18080; keep WinRM backend until §18.2 gate passes.

Follow-up Python PR (phase 2 — cutover): agent sole backend; delete winrm_backend.py and PS orchestration. Keep artifact_server.py.

Do NOT delete legacy until QEMU scratch install passes §18.2 checklist.

Tests: Go unit tests on macOS; Python httptest mock agent; QEMU gate before cutover.
```

## 21. Install & setup flows (target design)

Target end-to-end flows for a **clean greenfield** Fenpod — one guest control plane, one readiness wait, one verify gate. Interim WinRM/PS paths in the repo are **not** documented here (see §2, §12).

Sources: `project/run_up.py`, `automate.py`, `drivers/qemu/create_vm.py`, `build_provisioning_iso.py`, `executor/guest_convergence.py`, `workflow_resume.py`, `deployment_hardening.py`, install handoff (`install_qmp_events.py`, `install_disk_handoff.py`).

### 21.1 Canonical flows (shipping design)

#### A. `project up --from-scratch --apply-guest` (full stack)

```text
load_project_state_plan + run_state_preflight          host staging, ISO, catalog artifacts
        │
run_automate(from_scratch)
        │   iso_download → create_vm (agent on provisioning ISO)
        │   guest_wait: install_handoff_complete AND GET /v1/health
        │
run_guest_state_apply
        │   AgentGuestExecBackend
        │   POST /v1/tasks/fenpod.catalog-plan (additional catalog)
        │   progress via agent → artifact HTTP
        │
verify_guest_provisioning_once                         ready.json + guest-provision-check task
host_script_deploy_steps + guest-recipe (optional)
```

**Key files:** `project/run_up.py`, `automate.py`, `executor/guest_convergence.py`, `drivers/guest/readiness.py`.


#### B. `fenpod automate`

ISO → create-vm → **wait_for_guest_automation_ready** → done (bootstrap verified via agent markers during wait).

#### C. `fenpod create-vm` (standalone)

`create_dispatch` → `run_qemu_create_vm`: build spec → `prepare_system_provisioning` → repack install ISO (ARM64) → QEMU launch → schedule install handoff worker.

#### D. `project state apply --guest` (existing disk)

`wait_for_guest_automation_ready` → `AgentGuestExecBackend` catalog apply.

#### E. `fenpod resume` / failure recovery

`gather_workflow_snapshot` (agent `/v1/health`, provisioning ISO freshness, provision check task) → menu → continue automate or apply.

### 21.2 Anti-patterns eliminated (not in shipping design)

| Anti-pattern | Shipping design |
|--------------|-----------------|
| WinRM guest exec | **Deleted** — agent HTTP only |
| PowerShell guest orchestration | **Deleted** — Go tasks |
| Dual guest-wait implementations | **One** `wait_for_guest_automation_ready()` |
| WinRM-up during install handoff | Wait on **handoff + agent health**, never WinRM |
| Triple provisioning verify | **One** verify gate after apply |
| Duplicate UAC application | Once in agent bootstrap |
| PS script seed on ISO | Agent binary + JSON plans only |
| PS progress chain | Agent POST only |
| Chunked WinRM file copy | Agent file API + artifact fetch |

### 21.3 Flow summary

```text
project up --from-scratch --apply-guest
        │
run_state_preflight (unchanged host staging)
        │
run_automate
        │   create_vm → provisioning ISO includes fenpod-agent.exe
        │   guest_wait: handoff complete AND GET /v1/health
        │   [optional: GET /v1/ready when bootstrap profile done]
        │   SKIP uac_policy / verify when agent reports ready.json
        │
run_guest_state_apply
        │   AgentGuestExecBackend throughout
        │   catalog tasks via POST /v1/tasks/…
        │   progress on artifact HTTP from agent
        │
ONE verify gate: `ready.json` + provision-check task
```



### 21.4 Hardening (fail closed + observable)

| Area | Design |
|------|--------|
| **Readiness** | `/v1/health` + `install_handoff_complete`; explicit stall errors |
| **Bootstrap proof** | `ready.json` + `bootstrap.log`; `deployment_hardening` |
| **Install debug** | `/ui/provision` + `/ui/logs`; URL in `failure_report` |
| **Catalog failure** | Job status + stderr in `/ui/jobs/{id}` |
| **File integrity** | Atomic upload + optional SHA-256 |
| **Auth** | Token bearer; constant-time compare |
| **ISO build** | Agent PE required; fail closed at staging validate |

### 21.5 Unified guest readiness (host refactor)

Replace parallel waits with one module (e.g. `drivers/guest/readiness.py`):

```python
def wait_for_guest_automation_ready(
    *,
    vm_name: str,
    qemu_vm_dir: Path | None,
) -> ReadinessResult:
    """Poll until install handoff (if any) is done and agent /v1/health succeeds."""
```

**Logic:**

1. If `qemu_vm_dir` and `install_handoff_awaiting()` → not ready (no agent calls yet).
2. After handoff complete: poll **`GET http://127.0.0.1:18080/v1/health`** with token.
3. During bootstrap window: require **`/v1/info` `setupPhase == "ready"`** or `ready.json`.

**Single consumer API** for: `automate`, `apply --guest`, `workflow_resume`.


### 21.6 Verification consolidation

| Check | Once |
|-------|------|
| SYSTEM bootstrap finished | `ready.json` + `bootstrap.log`; `GET /ui/provision` |
| VC++/ACE/catalog | `fenpod.guest-provision-check` task → JSON result |
| Provisioning ISO freshness | Host `audit_existing_vm_deployment` |
| Stale disk / missed SetupComplete | Recreate VM (`--from-scratch`) — invariant unchanged |

**`defer_guest_provision_checks`:** skip verify in automate; **one** agent verify after `apply --guest` in `run_up`.

### 21.7 Install handoff × agent interaction

ARM64 unattended: detached QMP worker → disk-only relaunch (`install_disk_handoff.py`). Host must **not** treat guest as ready until handoff completes **and** agent health succeeds.

**Agent-aligned behavior:**

| Install phase | Host should wait for | Should NOT use as ready |
|---------------|----------------------|-------------------------|
| Windows copying / specialize | Handoff worker running | Agent HTTP |
| First boot to desktop / OOBE | Handoff complete | Premature catalog apply |
| SetupComplete running | Agent `setupPhase=bootstrap` or log tail | Catalog apply |
| Post-bootstrap | **`/v1/health` + `ready.json`** | — |
| Steady apply | `/v1/health` | — |

**Optional agent enhancement:** `GET /v1/info` exposes `installHandoffHint` (read-only) so `/ui` shows “SetupComplete running” vs “service ready” — reduces `install-boot.log` spelunking.

### 21.8 Provisioning ISO and repack simplification

**Keep:** Single repacked install USB (Autounattend + provisioning payload + virtio) as primary ARM64 path.

**Required on staging:**

```text
fenpod-agent.exe
config.json
token.txt
fenpod-agent-bootstrap.cmd      # optional thin SetupComplete launcher
```

**Not on staging:** guest orchestration `.ps1` files, diagnostics PS bundle, WinRM enablement.

**Harden at build:** `validate_provisioning_staging()` requires agent artifacts — unconditional.

### 21.9 Unattended timeline (shipping)

| Phase | Layers |
|-------|--------|
| B specialize | cmd → stage copy (+ agent files) |
| C SetupComplete | cmd → **agent bootstrap** → Go tasks |
| D FirstLogon | **agent bootstrap** (idempotent) |
| E automate wait | **agent health** + handoff gate |
| E apply | **agent HTTP** → Go catalog tasks |
| E verify | **agent ready** + provision-check task |

**One** guest exec transport; **one** bootstrap orchestrator; **one** progress path.

### 21.10 Orchestrator work (phased)

Split into **pre-gate** (additive; legacy keeps working) and **post-gate** (cutover per §18.3).

**Pre-gate (safe on `main`):**

1. **`standard_nat_rules()`** — `fenpod-agent` `18080→8080` only (no `:5985`).
2. **`AgentGuestExecBackend`** — `drivers/factory.py` + `protocols.py`.
3. **`wait_for_guest_automation_ready`** — merge automate + apply waits (§21.5).
4. **`automate` step plan** — “Wait for guest agent”; poll `/v1/health`.
5. **`run_up`** — single post-apply agent verify.
6. **`guest_convergence`** — remove `run_guest_dev_uac_policy` when bootstrap marker set.
7. **`build_provisioning_iso`** — stage agent; shrink PS bundle.
8. **`deployment_hardening`** — accept `C:\ProgramData\FenpodAgent\ready.json` as equivalent to `fenpod-setupcomplete ok`.
9. **Fix `create_dispatch` kwargs** — wire post-install / retry-unattended to QEMU spec.
10. **`workflow_resume` snapshot** — agent `/v1/health` when `FENPOD_GUEST_EXEC=agent`.

**Post-gate only (after §18.2):**

11. Default guest exec → agent (remove `FENPOD_GUEST_EXEC`).
12. Remove WinRM NAT `:5985` and delete `winrm_backend.py` / PS orchestration (§12.10).
13. Provisioning ISO: agent-only SetupComplete; no guest `.ps1` bundle.

### 21.11 Success metrics

Track during rollout:

| Metric | Target |
|--------|--------|
| WinRM round-trips on scratch install | **0** |
| Guest orchestration `.ps1` on ISO | **0** |
| Guest wait implementations | **1** |
| Provisioning verify code paths | **1** |
| Host deps for guest exec | **httpx** (or stdlib) — **no pywinrm** |
| Failed install diagnosis | **`/ui/` URL in failure_report** |

### 21.12 Section cross-reference

| § | Content |
|---|---------|
| §7 | Timeline + ISO bootstrap |
| §12 | Files to delete + task mapping |
| §13 | Sole `AgentGuestExecBackend` |
| §18 | Build order + VM validation gate |
| §21 | End-to-end flows + readiness |


---

## Summary

Fenpod guest automation is a **CGO-free Go agent** (`fenpod-agent.exe`) as the **only** control plane at release, plus the existing host **artifact HTTP** server for bulk serve and progress ingest. The agent ships on the **provisioning ISO** and bootstraps at SetupComplete as **LocalSystem**. The Python orchestrator talks **agent HTTP only** (NAT `:18080`). There is **no WinRM**, **no guest PowerShell orchestration**, and **no permanent compatibility layer** — greenfield from day one. **Implementation:** validate the agent on a QEMU VM (§18.2) **before** deleting interim WinRM/PS code so `main` never sits broken mid-refactor. Operators debug via **`/ui/`** in the browser.