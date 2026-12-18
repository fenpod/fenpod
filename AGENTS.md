# Agent memory — Fenpod / windows-vm-harness

Guidance for agents working in this repo. Read this when exploring **display**, **QEMU launch**, **guest UX**, or **Apple Silicon Windows** behavior.

## External projects (inspiration, not dependencies)

| Project | Repo | Use as inspiration for |
|---------|------|-------------------------|
| **UTM** | https://github.com/utmapp/UTM | **Primary** reference for QEMU on **macOS / Apple Silicon**: custom QEMU fork, HVF, ARM `virt`, display/SPICE, process model. See also https://github.com/utmapp/CocoaSpice and UTM `Documentation/Architecture.md`, `Documentation/Graphics.md`. |
| **Quickemu** | https://github.com/quickemu-project/quickemu | Linux-first VM launcher: QEMU argv assembly, SPICE (`--display spice`), virtio, unattended Windows patterns. **Not** a reliable template for **Windows 11 ARM64 on Apple Silicon** (see caveats below). |

Do not copy code blindly; Fenpod is **CLI-first**, **declarative state**, and **fenpod-agent-automated** (not a GUI VM app).

### UTM (preferred on Apple Silicon)

- **Engine:** QEMU (custom fork: https://github.com/utmapp/qemu).
- **Display / SPICE:** SPICE is the main QEMU frontend for I/O; **CocoaSpice** bridges SPICE Pixman framebuffers to **Metal**. `UTMSpiceIO` connects the SPICE client to `UTMQemuVirtualMachine`.
- **Why SPICE:** USB forwarding, multiple displays, clipboard/resolution via guest SPICE agent.
- **Graphics:** virtio-gpu/virgl/ANGLE when available; otherwise ramfb/pixman through CocoaSpice. See UTM `Documentation/Graphics.md`.
- **macOS:** QEMU may run in a separate process; IOSurface shared by ID to the UI.

**Fenpod today:** Headless ARM launch uses `ramfb` + USB input only; automation is **fenpod-agent**. **The host CLI is Go only** (`packages/fenpod`, `./scripts/fenpod` / `./scripts/build-fenpod.sh` → `bin/fenpod`). The Python orchestrator was removed on 2026-11-17 (`FENPOD_HOST_IMPL=python` is rejected); Sumex/TARDOC, the ISO browser fallback (chromedp), and live e2e (`./scripts/e2e-qemu-local.sh`) all run through the Go CLI — see [docs/architecture/python-host-deprecation.md](docs/architecture/python-host-deprecation.md) and [host-python-to-go-migration.md](docs/architecture/host-python-to-go-migration.md). Study UTM for future **interactive display / SPICE**.

### Quickemu (selective; Linux host strength)

- **Strengths:** `.conf`-driven QEMU argv; SPICE (`-spice`, vdagent, usb-redir, `spicy`); ARM64 **`ramfb`** before virtio-gpu (aligned with our launch profile).
- **macOS:** `display_param_check` allows only **`cocoa`** or **`none`** — **not SPICE on Darwin**.
- **Win11 ARM64 on Apple Silicon:** Not a dependable reference; use our repack + unattended + fenpod-agent path instead.

## In-repo contrast

| Topic | Fenpod | UTM | Quickemu |
|-------|--------|-----|----------|
| macOS ARM display | ramfb, no SPICE | SPICE + Metal | cocoa only |
| Automation | agent :18080 | GUI | SSH/SPICE |

## Canonical docs

- `docs/qemu.md` — **Clean reinstall:** `./scripts/qemu-from-scratch.sh` or `project up --from-scratch`
- `packages/fenpod/internal/qemu/launch.go` — Go QEMU argv / HVF / ramfb launch
- `docs/architecture/external-inspiration.md`
- `docs/architecture/python-host-deprecation.md` — Phase 6 Go-vs-Python history; migration complete (Python removed 2026-11-17)

## Guest agent and PowerShell migration

- **Decision (complete):** guest control plane is **fenpod-agent only**. WinRM backend removed; `FENPOD_GUEST_EXEC` ignored.
- **Default guest exec:** agent HTTP + structured tasks (`FENPOD_AGENT_USE_TASKS` on by default). PowerShell orchestration fallback is **removed** (no fallback path exists in the Go host).
- **§18.3:** guest orchestration PowerShell is removed from ISO and harness (specialize stage + recipes + project scripts remain). See [docs/architecture/agent-ps-migration.md](docs/architecture/agent-ps-migration.md).
- **Historical dual-backend notes:** [docs/architecture/dual-backend-history.md](docs/architecture/dual-backend-history.md).

