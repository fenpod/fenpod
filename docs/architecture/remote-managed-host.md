---
title: Remote managed Windows host (Pro)
description: Pro-only attach of fenpod-agent to an existing Windows machine with secure enrollment and one-shot install.
editLink: https://github.com/fenpod/fenpod/edit/main/docs/architecture/remote-managed-host.md
---

# Remote managed Windows host (Pro)

> **Fenpod Pro feature — design note.** `fenpod remote` is not available in the Community edition; this page is kept here as the public specification of how the feature works.

**Status:** draft specification — **Phase 1 controller + enroll pack landed**; secure channel and day-2 `--target remote:` are next.  
**Edition:** **Fenpod Pro only**  
**Related:** [editions (product)](../editions.md), [editions (architecture)](editions.md), [agent design](fenpod-guest-automation-agent-design.md), [generic projects](generic-projects.md)

## 1. Problem

Operators sometimes already have a **real Windows install** (physical PC, corporate VM, cloud Windows, nested hypervisor) and want Fenpod’s **agent automation + tray** without `create-vm` / QEMU.

Today that is only possible by hand:

- Copy `fenpod-agent.exe`, write `config.json` + `token.txt`, run `bootstrap --install-service`.
- Agent defaults to **`0.0.0.0:8080` over plain HTTP** with a **long-lived bearer token**.
- Host CLI assumes **QEMU NAT** (`hostfwd` → `127.0.0.1:18080`, artifact base `http://10.0.2.2:18765`).

That is awkward to install and **unsafe to expose** on a LAN or the Internet.

## 2. Goals

1. **Pro-only** product path: enroll an existing Windows machine as a *managed host*.
2. **One-shot Windows install** of agent + tray (minimal clicks / one elevated command).
3. **Security default-safe:** no cleartext WAN exposure; mutual auth; short-lived credentials; least-privilege task profiles.
4. **Host CLI parity** for day-2 ops that do not require a QEMU disk: `check-guest`, catalog/guest apply, guest-service, logs, inventory — against the enrolled host.
5. **Clear non-goals** so this does not become a remote-desktop product.

## 3. Non-goals

| Out of scope (v1) | Why |
|-------------------|-----|
| Replace RDP / VNC / Guacamole | Tray is status UI; interactive desktop stays RDP/OS tools |
| Manage Linux/macOS remotes | Agent is Windows-only |
| Unattended Internet exposure without a tunnel | Too dangerous; require VPN/SSH or outbound-only relay |
| Community edition | License-gated Pro feature (host CLI + signed enroll packages) |
| Wipe/reimage the remote OS like `--from-scratch` | Different product; keep disposable VMs for that |

## 4. Personas

| Persona | Need |
|---------|------|
| **Regulated / local-first** | Automate a blessed physical Windows box; data must not leave the site |
| **Platform engineer** | Enroll a few lab PCs; same `state/target.yaml` as QEMU projects |
| **App developer** | Point Fenpod at an existing Win11 laptop for MSI/toolchain loops |

## 5. Product surface (operator UX)

### 5.1 Concepts

- **Managed host** — an enrolled Windows machine running `fenpod-agent` (Pro build).
- **Controller** — macOS/Linux machine running Pro `fenpod` CLI.
- **Enrollment** — one-time pairing that installs the agent and establishes trust.
- **Connection** — ongoing authenticated channel used by `fenpod` verbs.

QEMU VMs remain the default path. Managed hosts are an **alternate target** selected per project or per command.

### 5.2 CLI sketch (Pro)

```bash
# On the controller (Pro binary + valid license)
fenpod remote init my-lab-pc                 # pairing + enroll pack (PS1 + CA + manifest)
fenpod remote package my-lab-pc              # re-emit pack without new pairing
fenpod remote status my-lab-pc
fenpod remote doctor my-lab-pc
fenpod remote complete-claim my-lab-pc ./enrollment-claim.json
fenpod remote list                           # all enrolled hosts
fenpod remote revoke my-lab-pc               # invalidate enrollment

# Day-2 (same verbs, different transport) — not implemented yet
fenpod --target remote:my-lab-pc check-guest
fenpod --target remote:my-lab-pc apply --guest --project ./projects/my-project
fenpod remote logs my-lab-pc
```

Project opt-in (`fenpod.toml`):

```toml
[remote]
host_id = "my-lab-pc"
# optional: require managed host (fail if only QEMU configured)
required = true
```

### 5.3 Windows one-shot install

From `fenpod remote init`, the controller prints **one** of:

**A — Elevated PowerShell one-liner (LAN / VPN):**

```powershell
# Run elevated on the Windows machine
irm https://<controller-or-bundle-host>/e/<pairing> | iex
```

**B — Offline USB / file drop (shipped now as a folder pack):**

```text
hosts/<id>/
  enroll-manifest.json
  controller-ca.pem
  Install-FenpodRemoteHost.ps1
  README.txt
  fenpod-agent.exe          # operator drops Pro agent beside the script
```

**C — Signed one-shot EXE (planned):**

```text
Fenpod-Remote-Enroll-my-lab-pc.exe   # single elevated bootstrapper
```

The bootstrapper / PS helper:

1. Verifies package signature (Authenticode and/or Fenpod Ed25519 enroll signature).
2. Installs Pro `fenpod-agent` under `C:\Program Files\Fenpod Agent\`.
3. Writes locked-down `config.json` (see §6).
4. Installs/starts the Windows service + tray in the interactive session.
5. Completes enrollment handshake with the controller (or writes a claim file for air-gap).
6. Shows a clear success/fail UI (and tray “enrolled” state).

No manual token file editing. No “copy exe + edit JSON” as the happy path.

## 6. Security model

### 6.1 Threat model (summary)

| Threat | Mitigation |
|--------|------------|
| Bearer token stolen on the wire | TLS required; no cleartext HTTP for remote profile |
| Token stolen from disk | Short-lived agent certs + refresh; DPAPI-protect material; revoke |
| Agent bound on `0.0.0.0` on corporate Wi‑Fi | Default **loopback or VPN-only**; explicit opt-in for LAN bind |
| Compromised controller | Per-host enrollment keys; revoke; audit log |
| Supply-chain of install script | Signed enroll package; pinned URLs; checksum in pairing banner |
| Over-broad task surface | Remote profile allow-list (subset of runtime tasks) |
| Confused deputy / SSRF to artifact URLs | Explicit allow-list of artifact bases per enrollment |

### 6.2 Trust & transport (v1 recommendation)

**Outbound-first enrollment (preferred):**

```mermaid
sequenceDiagram
  participant C as Controller (fenpod Pro)
  participant W as Windows host
  participant A as fenpod-agent

  C->>C: remote init → pairing code + enroll package
  W->>C: Bootstrapper downloads package (HTTPS) or offline EXE
  W->>A: Install service (locked config)
  A->>C: Outbound mTLS/WebSocket connect (claim pairing code)
  C->>A: Issue host certificate + remote profile policy
  Note over C,A: Later RPCs over same channel (no inbound WAN ports)
```

Why outbound-first:

- Works behind NAT/firewall without opening inbound 8080.
- Avoids the current “expose agent HTTP on the LAN” footgun.
- Matches how modern remote agents (Tailscale, cloud agents) enroll.

**Fallback (trusted LAN only):** controller dials `https://host:8443` with **mTLS** (agent presents enroll cert). Still no plain HTTP.

### 6.3 Identity

| Material | Lifetime | Storage |
|----------|----------|---------|
| Pairing code | minutes (single use) | Controller memory + enroll package |
| Host device cert (client) | days–months, renewable | Windows cert store / DPAPI |
| Controller CA / server cert | long-lived, rotatable | `~/.config/fenpod/remote/` |
| Task session capability token | minutes | ephemeral on channel |

**Do not** ship long-lived static `token.txt` as the remote auth mechanism. Keep today’s QEMU bearer token for **local NAT-only** guests; remote profile uses certs.

### 6.4 Default listen / exposure policy

Remote-enrolled agents:

| Setting | Default |
|---------|---------|
| `listen` | `127.0.0.1:8080` **or** channel-only (no local HTTP server for RPCs) |
| Cleartext HTTP | **Denied** for remote profile |
| LAN bind `0.0.0.0` | Requires `remote.allow_lan_bind=true` **and** mTLS |
| `rawExecEnabled` | **false** (unchanged) |
| Allowed tasks | **Remote allow-list** (below) |

### 6.5 Remote task allow-list (v1)

Allow (illustrative):

- Health/ready/info, inventory, logs tail
- Catalog plan apply, toolchain recipes (Pro), guest_script / post_script
- Service list/start/stop (declared services)
- Optional features, update-policy helpers
- Agent upgrade (signed package only)
- Enable RDP **only if** project policy opts in

Deny by default:

- Arbitrary raw exec
- Unrestricted file write outside staging roots
- Credential dumping / SAM access helpers (never)
- Silent disable of firewall/Defender unless explicit project flag + confirmation

### 6.6 Controller license gate

All `fenpod remote *` and `--target remote:…` paths require:

1. Pro-capable binary (`pro_binary`)
2. Valid Pro license (or `FENPOD_PRO_DEV=1` for maintainers)

Community binaries must not link the remote register package (same pattern as `fenpod_pro` overlay).

## 7. Architecture

### 7.1 Components

| Component | Repo | Role |
|-----------|------|------|
| `fenpod/pro/remote` | fenpod-pro | Host CLI: init, status, dialer, revoke |
| Enroll bootstrapper | fenpod-pro (signed artifact) | Windows EXE/MSI one-shot installer |
| Agent remote profile | fenpod-agent (+ Pro tag) | Outbound connector, cert store, policy |
| Controller state | `~/.config/fenpod/remote/hosts.json` | Host inventory (ids, fingerprints, last seen) |

Community agent keeps bootstrap for QEMU ISO. Remote connector is Pro-gated at link or runtime license (prefer **link-time** in Pro agent builds).

### 7.2 Mapping existing abstractions

| Today (QEMU) | Remote managed host |
|--------------|---------------------|
| `~/.fenpod/qemu/<vm>/` | `~/.config/fenpod/remote/<host_id>/` |
| NAT `18080 → 8080` | Secure channel / mTLS endpoint |
| `agent-token.txt` | Device cert + session tokens |
| Artifact HTTP `10.0.2.2:18765` | Controller-side proxy over channel **or** pre-staged HTTPS artifact URL allow-list |
| `wait-guest` | `remote wait` / channel ready |
| Tray | Same tray; shows “Managed by Fenpod” + controller name |

### 7.3 Artifact delivery

QEMU guests pull from host user-net. Remotes cannot use `10.0.2.2`.

v1 options (pick in implementation ADR):

1. **Channel file proxy** — controller serves `/harness` bytes over the secure channel (closest parity).
2. **HTTPS artifact base** — enroll writes `artifactHttpBase` to an allow-listed HTTPS origin (Pages, internal mirror).

Prefer (1) for air-gapped labs; support (2) for enterprise mirrors.

## 8. Easy install — detailed flow

### 8.1 `fenpod remote init <id>`

Outputs:

1. Pairing code (e.g. `WBOX-7K2Q-9MPL`) and expiry.
2. Enroll package URL **or** local path to `Fenpod-Remote-Enroll-<id>-<osarch>.exe`.
3. Fingerprint of controller enrollment CA (user verifies on Windows UI).
4. Optional QR code encoding the one-liner (terminal ANSI / PNG in `~/.config/fenpod/remote/<id>/`).

### 8.2 Bootstrapper UX (Windows)

Elevated wizard / silent flags:

```text
Fenpod-Remote-Enroll.exe /quiet /pair=WBOX-7K2Q-9MPL /controller=https://…
```

UI copy:

- Product name + “Fenpod Pro managed host”
- Controller fingerprint
- Scopes: “This PC will accept automation from the paired controller”
- Link to EULA

On success: service running, tray visible, controller `remote status` → `connected`.

### 8.3 Air-gapped

1. Controller writes enroll EXE to USB.
2. Bootstrapper completes local install and drops `enrollment-claim.json`.
3. Operator copies claim back; `fenpod remote complete-claim <id> ./enrollment-claim.json`.

## 9. Day-2 operations

| Verb | Behavior |
|------|----------|
| `remote status` | Online/offline, agent version, last apply, cert expiry |
| `remote doctor` | Channel, clock skew, disk space, Defender noise, tray session |
| `check-guest` / apply | Same planners; transport = remote channel |
| `remote upgrade-agent` | Push signed Pro agent; reuse existing agent-upgrade task |
| `remote revoke` | Invalidate cert; agent enters inert mode (health only) until re-enrolled |
| `remote uninstall` | Instructs agent to uninstall service (requires confirmation) |

Interactive desktop: document **RDP** (and optional `enable-rdp` policy). Do not build a proprietary remote desktop.

## 10. Phased delivery

### Phase 0 — Spec + spikes — **done**

- Threat model in this doc; prefer outbound WS+mTLS (Tailscale documented as alternative).

### Phase 1a — Controller + enroll pack — **landed**

- Pro CLI `remote init|package|list|status|doctor|revoke|complete-claim`
- Controller store + enrollment CA under `~/.config/fenpod/remote/`
- USB/share pack: `enroll-manifest.json`, `controller-ca.pem`, `Install-FenpodRemoteHost.ps1`, README
- Air-gap `enrollment-claim.json` → `complete-claim`
- Agent install defaults to **loopback** listen (not LAN-exposed)

### Phase 1b — Secure LAN attach (MVP) — **next**

- mTLS HTTPS listener on Windows **or** outbound WS to controller (using controller CA)
- Signed enroll EXE (amd64 + arm64) wrapping today’s PS pack + Pro agent
- `fenpod --target remote:<id> check-guest` + one sample `apply --guest`
- Remote allow-list; keep loopback-only until channel is up

### Phase 2 — Parity

- Channel artifact proxy (replace QEMU `10.0.2.2` assumptions)
- Project `[remote]` integration
- Agent upgrade + live revoke → inert mode
- Tray “managed host” states

### Phase 3 — Hardening

- Cert rotation, audit log export, SIEM hooks
- Optional IdP-bound enrollment (enterprise)
- Policy packs (forbid enable-rdp, forbid Defender changes)

## 11. Testing

| Layer | Tests |
|-------|-------|
| Unit | Enrollment crypto, allow-list, config lockdown |
| Integration | Windows VM **as** managed host (QEMU still OK as testbed): enroll from host CLI, apply catalog subset |
| Negative | Expired pairing, revoked cert, Community binary rejected, cleartext denied |
| UX | Bootstrapper quiet/fail paths; fingerprint mismatch |

Do **not** require a physical PC in CI; use a disposable QEMU guest enrolled via the remote path (no NAT token shortcut).

## 12. Risks & open decisions

| ID | Topic | Options | Recommendation |
|----|-------|---------|----------------|
| R1 | Transport | Outbound WS+mTLS / SSH reverse / Tailscale | Outbound WS+mTLS in-tree; document Tailscale as alternative |
| R2 | Artifact path | Channel proxy vs HTTPS mirror | Channel proxy for v1 |
| R3 | Agent HTTP | Keep local HTTP behind mTLS vs channel-only RPCs | Channel-only RPCs; optional local debug loopback |
| R4 | Pairing UX | One-liner vs EXE-only | Both; EXE is source of truth |
| R5 | License on guest | Guest license file vs Pro agent binary | Pro agent binary + controller license (aligned with toolchain fix) |

## 13. Acceptance criteria (MVP)

1. From a Pro controller, `fenpod remote init lab1` produces a pairing artifact in &lt;5 seconds.
2. On a clean Windows 11 machine, elevated enroll EXE completes in &lt;2 minutes on LAN/VPN and shows tray + `remote status` → connected.
3. No cleartext agent HTTP is reachable from another LAN host by default (`nmap`/curl check).
4. Stolen pairing code after expiry cannot enroll.
5. `fenpod --target remote:lab1 check-guest` returns ok against the enrolled host.
6. Community `fenpod` has no `remote` command and cannot dial enroll endpoints.
7. Docs: operator guide + threat model summary linked from [editions](../editions.md).

## 14. Documentation / packaging deliverables

- Operator page: “Enroll an existing Windows PC (Pro)”
- Maintainer: how to sign enroll bootstrapper
- EULA blurb: managed host scope
- Release: the Pro release includes `fenpod-remote-enroll-windows-amd64.exe` + `…-arm64.exe`

## 15. Implementation sketch (packages)

```text
fenpod-pro/
  remote/           # CLI register + dialer + hosts store
  enroll/           # bootstrapper build (go generate / WiX later)
fenpod/
  packages/fenpod-agent/
    internal/remote/   # connector (build tag fenpod_pro)
  docs/architecture/remote-managed-host.md  # this spec
```

Host gate mirrors existing Pro register:

```go
//go:build fenpod_pro
ext.RegisterHostCLI("remote", cmdRemote)
```

---

**Summary:** Pro-only *managed host* enrollment with a signed one-shot Windows installer, outbound/mTLS transport, locked-down listen defaults, and CLI targeting so existing Windows machines can be automated without turning Fenpod into an insecure Internet backdoor.
