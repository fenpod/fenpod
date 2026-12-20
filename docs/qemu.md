# QEMU hypervisor

Fenpod uses **QEMU** (`runtime.hypervisor: qemu`) on macOS and Linux for Windows 11 ARM64/x64 guests.

## Guest automation

- **fenpod-agent** over NAT port **18080** → guest **8080** (always; no env switch).
- **RDP** over NAT port **3389** (enabled in SetupComplete; use OS RDP client for desktop + clipboard).
- **Unattended** install (default): repacked install ISO (`Autounattend.xml`, `efisys_noprompt`, virtio drivers, provisioning payload on the same stick). Bundled template: `packages/windows-vm/templates/win_nt6_unattended.xml` (Apache-2.0). Override with **`FENPOD_UNATTEND_TEMPLATE`**.
- **Guest integration (repack):** virtio-win guest drivers (viostor, NetKVM, Balloon, **viogpudo**) and optional **qemu-ga** install during SYSTEM SetupComplete from `fenpod-qemu-virtio-guest/` on the install USB.
- **Attended** install (debug / physical-USB-like): `fenpod create-vm --attended` — minimal repack (noprompt EFI + viostor + **bypass-only** `Autounattend.xml` for Win11 TPM/Secure Boot checks; disk/OOBE stay manual), no QMP install-media eject. Complete OOBE in QEMU; SetupComplete installs fenpod-agent and virtio guest drivers, then **`fenpod mark-install-complete <VM_NAME>`** and **`fenpod automate --vm-name <VM_NAME>`**.

## Host tools

Install / verify in one step from a checkout: **`./install.sh`** (CLI + host tools when missing), or **`fenpod setup-host --install`** then **`fenpod setup-host`**.

| Tool | Purpose |
|------|---------|
| `qemu-system-aarch64` / `qemu-system-x86_64` | VM |
| `xorriso` | ARM64 install ISO / provisioning ISO build |
| `p7zip` (`7z`/`7zz`) | **Required on macOS and Linux** — Windows install ISO extract fallback (`hdiutil` / `bsdtar` failures) |
| `virtio-win.iso` | WinPE virtio drivers (downloaded on first `create-vm`) |
| `wimlib-imagex` | Optional edition detection (`fenpod image resolve-index`) |

## Environment

| Variable | Purpose |
|----------|---------|
| `FENPOD_HARNESS_ROOT` | Path to the fenpod checkout (guest assets in `packages/windows-vm/`) when the `fenpod` binary runs outside it |
| `FENPOD_HYPERVISOR` | Not read by the CLI (QEMU is the only hypervisor); the e2e scripts still export `qemu` |
| `FENPOD_AGENT_USE_TASKS` | `1` (default) — the guest is driven through structured agent tasks |
| `FENPOD_AGENT_TASKS_FALLBACK` | Ignored: the PowerShell fallback was removed, agent task failures always fail closed |
| `FENPOD_AGENT_TOKEN` | Override bearer token for agent API (default from provisioning ISO / VM state dir) |
| `FENPOD_AGENT_BINARY` | Override path to `fenpod-agent.exe` when building provisioning ISO |
| `FENPOD_SKIP_QEMU_CHECK` | Skips QEMU tool checks in `setup-host` (CI) |
| `FENPOD_UNATTEND_TEMPLATE` | Path to `win_nt6_unattended.xml` |
| `FENPOD_QEMU_INSTALL_HANDOFF` | `0` — disable disk-only QEMU relaunch after setup copy (default **on**) |
| `FENPOD_QEMU_INSTALL_HANDOFF_RESET_GRACE_SEC` | After ARM warm reboot (RESET without SHUTDOWN), seconds before **agent** readiness probes start (default **90**) |
| `FENPOD_QEMU_INSTALL_HANDOFF_UEFI_STALL` | `0` — disable UEFI-stall fast handoff after warm reboot (default **on**) |
| `FENPOD_QEMU_INSTALL_HANDOFF_UEFI_STALL_MIN_DEFER_SEC` | Min seconds after warm-reboot defer before UEFI-stall may stop QEMU (default **600**, never below warm-plateau defer) |
| `FENPOD_QEMU_INSTALL_HANDOFF_UEFI_STALL_STABLE_SEC` | Disk unchanged duration for UEFI-stall handoff (default **90**) |
| `FENPOD_QEMU_INSTALL_HANDOFF_WARM_PLATEAU_MIN_DEFER_SEC` | Min seconds after warm-reboot defer before plateau may stop QEMU (default **600**) |
| `FENPOD_QEMU_INSTALL_HANDOFF_WARM_PLATEAU_STABLE_SEC` | Disk unchanged duration for warm plateau (default **300**) |
| `FENPOD_QEMU_INSTALL_HANDOFF_WARM_PLATEAU_MIN_GIB` | Max qcow2 size used as the warm-plateau cap (default **12** GiB). Adaptive floor is `peak * 0.88` so ARM copies that stall near **10.7 GiB** still hand off. |
| `FENPOD_QEMU_ENABLE_VIRTIO_GPU` | `1` — add **virtio-gpu-pci** + install **viogpudo** (can break Win11 ARM display; default off) |
| `FENPOD_QEMU_ZOOM` | Default **`2`** on macOS and on Linux when `DISPLAY`/`WAYLAND_DISPLAY` is set; **`off`** on headless Linux (CI/ssh). `1` = 1:1 window; `fit` = stretch only; `off`/`none` = `-display none` + daemonize on Linux. Integer `N` = zoom-to-fit + best-effort N× window resize. Backend: **cocoa** (macOS) / **gtk** (Linux). |
| `FENPOD_QEMU_DISPLAY` | Full `-display` override (wins over zoom), e.g. `cocoa`, `gtk,zoom-to-fit=on`, `none`. |
| `VM_USER` / `VM_PASSWORD` | Guest local admin for RDP / interactive login (defaults `FenpodVm` / `FenpodVm!ChangeMe`) |

### Speed

| Variable | Purpose |
|----------|---------|
| `FENPOD_VM_CPUS` / `FENPOD_VM_MEMORY_MB` | VM size. Default: from the project's `runtime.resource_profile` (small, medium, large), limited by what the host has |
| `FENPOD_QEMU_DISK_CACHE`, `FENPOD_QEMU_DISK_AIO`, `FENPOD_QEMU_DISK_DISCARD`, `FENPOD_QEMU_DISK_IOTHREAD` | Overrides for the system disk's QEMU settings |
| `FENPOD_QEMU_VIRTIO_PARTIAL_FETCH` | `0` — always download the whole driver ISO (Pro fetches only the two driver folders it needs) |
| `FENPOD_GUEST_ACTIVITY_SIGNALS` | `0` — go back to waiting on which Windows processes exist instead of what they are doing |
| `FENPOD_GUEST_SHUTDOWN_TIMEOUT_SEC` | How long Windows gets to shut down before a save is given up (default **180**) |
| `FENPOD_WINGET_DOWNLOADER` | Guest: `do` — Delivery Optimization; `default` — leave winget's settings alone. Default: direct downloads |

`fenpod project up` ends with **Where the time went**, one line per phase (also
`timings` in `--format json`).

`fenpod stop-vm` shuts Windows down (through the guest agent, else the ACPI power
button) and waits for it; `--force` cuts the power at once.

### Step timing

`fenpod project up` records how long each deploy step took in **`<project>/.fenpod/step-durations.json`** and uses that history for the time-remaining estimate of later runs. Delete the file to reset the history.

## VM layout

- State: `~/.fenpod/qemu/<VM_NAME>/`
- Commands: `fenpod create-vm`, `mark-install-complete`, `list-vms`, `destroy-vm`, `check-guest`

## Clean reinstall (host only)

Use this when a guest is half-provisioned, RDP was fixed manually, or you changed provisioning / unattend / catalog code in the repo. **No manual steps inside the QEMU window** are required for a full scratch run.

### One command (repo checkout)

```bash
cd /path/to/fenpod
./scripts/qemu-from-scratch.sh          # uses the Go fenpod (bin/fenpod via ./scripts/fenpod)
# optional: ./scripts/qemu-from-scratch.sh --apply-guest
```

### Pre-flight checklist

| Requirement | Notes |
|-------------|--------|
| **QEMU** | `qemu-system-aarch64` (Apple Silicon) or `qemu-system-x86_64` — `fenpod setup-host` |
| **Windows ISO** | Client ISO in `packages/windows-vm/iso-drop/`, `--windows-iso <path>`, or `fenpod image download` |
| **Host tools** | `xorriso`, **`p7zip` (`7z`)** — install via `./install.sh` or `fenpod setup-host --install`. `pwsh` is optional (only `fenpod validate-powershell` uses it) |
| **fenpod CLI** | Go binary: `./scripts/build-fenpod.sh` (→ `bin/fenpod`) or `./install.sh`; no Python needed |
| **Do not set** | `FENPOD_QEMU_ENABLE_VIRTIO_GPU=1` on Win11 ARM (use **RDP :3389** instead) |

Default guest credentials (also written to `~/.fenpod/qemu/<VM>/launch-spec.json`):

- **User:** `FenpodVm` (or `VM_USER`)
- **Password:** `FenpodVm!ChangeMe` (or `VM_PASSWORD`)

### What `--from-scratch` does

1. Destroys the project VM under `~/.fenpod/qemu/<name>/` if it exists.
2. Refreshes **provisioning staging** from repo scripts (SetupComplete, catalog plans, agent + RDP, virtio guest).
3. Rebuilds the **repacked install ISO** (new cache fingerprint).
4. Runs **unattended** setup: specialize → `C:\Provisioning\fenpod`, **SetupComplete** (catalog initial plan with `artifact_path`, agent bootstrap, RDP).
5. Waits for **fenpod-agent** on `localhost:18080` (`GET /v1/health` + `/v1/info`).

Catalog install failures during SetupComplete log as **WARN** and continue agent/RDP bootstrap unless `FENPOD_SETUPCOMPLETE_STRICT=1`. The initial catalog plan does **not** schedule `shutdown /r` during SetupComplete (pending-reboot during Windows setup is normal); it exits **301** and SetupComplete continues to virtio, RDP, and agent service install.

**`setupcomplete.log`:** `C:\Provisioning\fenpod\setupcomplete.log` (must end with `fenpod-setupcomplete ok`). Mirror lines also land in `C:\ProgramData\fenpod\logs\unattended-install.log` as `[SetupComplete]`. If you only see the latter through RDP without `ok`, the run was interrupted (historically by catalog `shutdown /r /t 10` before agent ready).

### Install preflight (before QEMU starts)

`create-vm` refuses to launch the installer when generated artifacts fail checks:

| Check | What |
|-------|------|
| **Autounattend.xml** | Structure, WinPE drivers, placeholders expanded |
| **JSON** | Every `*.json` under staging (`catalog-plan-initial.json` and `catalog-plan-additional.json` may be `steps: []` when HOST_ISO installers are guest-apply via HTTP), `install-manifest.json`, `fenpod-provisioning.json`, repo manifests when present, repack `.iso.meta.json` at write time. Host `.fenpod/guest-catalog-plan.json` still requires steps for `apply --guest`. |
| **Provisioning staging** | Required layout, `.reg`/`.txt` ASCII, all `.ps1`/`.cmd` **ASCII-only**, `pwsh` parse when available |
| **windows-vm sources** | Repo `.ps1` parse (catches em-dash regressions before copy) |

Local: `brew install powershell` then `./scripts/check-powershell-syntax.sh`. Guest scripts must use ASCII `-`, not `—`.

### Purge stale ISO cache (important after script fixes)

If an older install stick lacked catalog `artifact_path` or stale `Stage-FenpodProvisioning.ps1`, delete cache **before** recreate:

```bash
rm -f packages/windows-vm/cache/fenpod-arm64-install-*.iso
rm -f packages/windows-vm/cache/fenpod-arm64-install-*.iso.meta.json
rm -rf packages/windows-vm/cache/provisioning-iso-staging
```

(`qemu-from-scratch.sh` does this by default.)

### Manual equivalent

```bash
unset FENPOD_QEMU_ENABLE_VIRTIO_GPU
fenpod setup-host --install
fenpod project up --project projects/test --from-scratch
```

### Verify success (host)

```bash
fenpod check-guest --project projects/test
# Expect: agent reachable · setupcomplete.log present · provision check ok
fenpod project up --project projects/test --apply-guest   # optional catalog/winget
```

**RDP:** `127.0.0.1:3389` with the same credentials (Windows App on macOS).

## Install handoff: real hardware vs QEMU

Unattended Windows setup is a **two-phase boot problem**. `Autounattend.xml` automates partitioning, image apply, users, and OOBE — but it **does not** tell UEFI to stop booting from install media. On real hardware, an operator (or deployment tool) must ensure phase 2 boots from **disk**, not USB/DVD/PXE.

### Phase 1 vs phase 2 (real hardware)

```mermaid
sequenceDiagram
    participant FW as UEFI firmware
    participant Media as Install USB / DVD / PXE
    participant Disk as Internal disk
    participant Setup as Windows Setup

    Note over FW,Setup: Phase 1 — must boot FROM install media
    FW->>Media: Boot WinPE
    Media->>Disk: Copy Windows image (4–17 GiB)
    Setup->>Setup: First reboot

    Note over FW,Setup: Phase 2 — must boot FROM disk (media gone or lower priority)
    alt Install media still wins boot order
        FW->>Media: Back into WinPE → loop / UEFI stall / setup error
    else Disk boots (USB removed or boot order fixed)
        FW->>Disk: Specialize → OOBE bypass → SetupComplete
    end
```

| Phase | Boot from | Who handles it |
|-------|-----------|----------------|
| **1 — WinPE / copy** | Install media | `Autounattend.xml`, WinPE drivers |
| **2 — specialize / OOBE** | Internal disk only | Same unattend + **firmware boot path** |

On a physical PC, phase 2 is handled by **removing the USB stick**, **one-shot boot menu**, **PXE-only deploy**, or an admin **changing UEFI boot order**. Microsoft docs assume install media is **not** attached through phase 2.

### What Fenpod automates

QEMU keeps the repacked install ISO in the VM command line as a **USB CD** until handoff. That is equivalent to **never unplugging the USB stick** — UEFI can keep seeing both install media and disk.

```mermaid
flowchart LR
    subgraph Real["Real hardware"]
        R1[Boot USB] --> R2[Copy to disk]
        R2 --> R3[Human removes USB]
        R3 --> R4[Reboot → disk]
    end

    subgraph Fenpod["Fenpod unattended (default)"]
        W1[Boot install ISO in argv] --> W2[Copy to qcow2]
        W2 --> W3{Handoff trigger}
        W3 -->|Soft| W4[QMP eject install CD<br/>QEMU keeps running]
        W3 -->|Hard| W5[SIGTERM + relaunch<br/>disk-only argv]
        W4 --> W6[Phase 2 on disk]
        W5 --> W6
    end
```

| Real hardware action | Fenpod equivalent |
|---------------------|-------------------|
| Remove USB stick | **Hard handoff:** stop QEMU, relaunch without install ISO in argv |
| Eject USB without power cycle | **Soft handoff:** QMP `blockdev-change-medium` / `eject` (QEMU unchanged) |
| Pick "Windows Boot Manager" at UEFI menu | Should not be needed after successful handoff |
| Leave USB in by mistake | Default QEMU launch until handoff — causes UEFI stall / boot loop |

**Attended mode** (`create-vm --attended`) skips automatic handoff — same as a human completing OOBE and boot choices, then `fenpod mark-install-complete`.

### Handoff execution paths (host)

```mermaid
flowchart TD
    T[Handoff trigger fires] --> G{Guest likely running?<br/>TCP :18080 or handoff-safe push}
    G -->|yes| S[Soft: stop worker, QMP eject install ISO]
    S -->|ok| OK1[Marker: qmp_eject_only<br/>QEMU unchanged]
    S -->|fail| H
    G -->|no| H[Hard: system_powerdown → SIGTERM → SIGKILL]
    H --> R[Relaunch disk-only QEMU]
    R --> OK2[Marker: disk_only_relaunch]
```

Soft handoff preserves a running Windows desktop and fenpod-agent. Hard handoff is the fallback when the guest is not reachable or QMP eject fails (e.g. monitor socket held by the handoff worker — fixed by stopping the worker first).

---

## Install phase detection (today) and reliability gaps

Handoff timing uses **proxy signals** because the host cannot see Windows Setup's internal state machine directly.

### Signals we use today

```mermaid
flowchart TB
    subgraph Host["Host-side signals"]
        D[qcow2 allocated bytes]
        Q[QMP RESET / SHUTDOWN / POWERDOWN]
        M[install-boot.log markers]
    end

    subgraph Guest["Guest-side signals (NAT)"]
        A[TCP :18080 open]
        H["/v1/health / /v1/ready"]
        P[handoff-safe artifact push]
    end

    D --> W[Handoff worker policy]
    Q --> W
    M --> W
    A --> W
    P --> W
    W --> Decision{Soft or hard handoff?}
```

| Signal | What it actually measures | Reliable when… | Misleading when… |
|--------|---------------------------|----------------|------------------|
| **Disk bytes** | Host qcow2 file growth | Copy phase progressing | **Plateau after copy** — specialize/desktop also plateau (~16–17 GiB) |
| **QMP RESET** | Guest reboot started | Cold reboot with following SHUTDOWN | **ARM warm reboot** — no SHUTDOWN; must defer |
| **QMP SHUTDOWN** | Guest powered off | Safe to stop QEMU | Rare on ARM64 mid-setup |
| **Disk plateau + timers** | No growth for N seconds | UEFI stuck at boot manager | **Windows at desktop installing** — disk stable, agent TCP open |
| **Agent TCP :18080** | Something listening on guest :8080 | Agent service up | **TCP open, HTTP hang** — partial bootstrap, post-SIGTERM limbo |
| **`/v1/health`** | Agent HTTP responding | Service fully up | Times out while TCP still open → `tcp-hang` |
| **`handoff-safe` push** | Agent thinks service is ready | Post-SetupComplete automation | Can fire **during setup**; **does not trigger handoff** (by design) |

### The core reliability problem (post-copy)

After the image copy finishes (~16.8 GiB on ARM64), several states look **identical** to our heuristics:

```mermaid
stateDiagram-v2
    [*] --> Copying: disk growing
    Copying --> WarmReboot: QMP RESET, no SHUTDOWN
    WarmReboot --> Specialize: boot from disk, setup running
    WarmReboot --> UefiStall: boot manager, USB still attached
    WarmReboot --> Desktop: setup done, OOBE bypassed
    Specialize --> Desktop
    UefiStall --> Desktop: after handoff
    Desktop --> AgentUp: fenpod-agent service

    note right of Copying
        disk bytes ↑ — easy to detect
    end note

    note right of WarmReboot
        All of these can show:
        disk plateau + agent TCP open
        → current policy confused
    end note
```

Verify runs (2026-07) showed:

1. **Disk plateau + `handoff-safe` + TCP open** → guest alive at **desktop**, not UEFI stall.
2. **Force-cap / UEFI-stall heuristics** still fired → **SIGTERM disk-only relaunch**.
3. After relaunch → **black framebuffer** + **tcp-hang** (agent never recovered).

The gap is not "detect copy finished" (disk threshold works) — it is **distinguishing post-copy states** (specialize vs UEFI stall vs desktop vs setup error) without killing a healthy guest.

---

## Install phase detection (template matching)

Fenpod classifies QEMU framebuffer screenshots during install handoff using
**reference template matching**, scoped by **locale** and **Windows version**
(``image_manifest_id`` from ``image-manifest.json`` / ``launch-spec.json``).

When Microsoft changes welcome, setup, or desktop UI for a release, capture
fresh references for that manifest id — templates are not portable across
major UI revisions.

### Template store layout

```
share/install-phase-templates/
  manifest.yaml
  en/
    win11-client-arm64/
      desktop/reference.png
      display_uninitialized/reference.png
      uefi_boot_manager/reference.png
      setup_error_dialog/reference.png
  de/   # future locales
```

Operator captures default to ``~/.fenpod/install-phase-templates/`` (overrides
bundled defaults; survives package upgrades).

### Dimensions

| Dimension | Example | Source |
|-----------|---------|--------|
| Locale | `en`, `de` | `FENPOD_INSTALL_PHASE_LOCALE` |
| Windows version | `win11-client-arm64` | `ISO_MANIFEST_ID` / `launch-spec.json` |
| Phase | `desktop`, `uefi_boot_manager`, … | manifest + PNG filename |

### Classifier pipeline

```mermaid
flowchart LR
    subgraph Capture
        QMP[QMP screendump] --> PNG[screenshots/latest.png]
    end

    subgraph Classify["classify_vm_install_phase()"]
        PNG --> T[Template tier<br/>locale + image id]
        PNG --> H[Heuristic fallback<br/>luminance / black ratio]
        T --> Phase[InstallPhase enum]
        H --> Phase
    end

    subgraph Policy["Handoff policy uses Phase + disk + QMP"]
        Phase --> P1{desktop or specialize?}
        P1 -->|yes + TCP open| Soft[Suppress hard handoff; soft eject]
        P1 -->|uefi_stall| HardOK[Hard handoff OK]
        P1 -->|setup_error| Fail[Loud fail, no SIGTERM]
        P1 -->|display_uninitialized| Wait[Defer recovery]
    end
```

**`InstallPhase` values:**

| Phase | Handoff action |
|-------|----------------|
| `winpe_copying` | Wait |
| `specialize` | Defer hard handoff |
| `uefi_boot_manager` | Hard or soft handoff |
| `setup_error_dialog` | Fail with screenshot path; no SIGTERM |
| `desktop` | Suppress UEFI-stall / force-cap; soft eject only |
| `display_uninitialized` | Wait (extend post-handoff grace) |
| `unknown` | Fall back to disk/QMP policy |

Disable classifier: ``FENPOD_INSTALL_PHASE_CLASSIFIER=0``.

### Wallpaper-safe matching (partial / alpha)

Desktop wallpaper (Spotlight) changes; do not match the full frame.

1. **`region` in manifest** — crop box before compare (e.g. taskbar `[0.0, 0.88, 1.0, 1.0]`).
2. **RGBA alpha** — transparent pixels in the reference are ignored. Capture with:

```bash
# install-phase is a Fenpod Pro command
fenpod install-phase capture-reference \
  --phase desktop \
  --from-screenshot ~/.fenpod/qemu/fenpod-vm-arm64/screenshots/latest.png \
  --image-manifest-id win11-client-arm64 \
  --locale en \
  --mask-region 0,0.88,1,1
```

Or erase wallpaper to transparency in Preview/GIMP; matcher uses pixels with alpha ≥ 128.

**OCR:** the Go host classifies phases with templates and alpha masks only; the optional Python OCR path (Apple Vision `ocrmac` / Tesseract via `fenpod[ocr]`) was removed with the Python host.

### CLI

`fenpod install-phase` is a **Fenpod Pro** command; in Community the classifier still runs during `fenpod automate` / `project up`, and `fenpod vm-screenshot` is available.

```bash
# Capture a reference after validating the on-screen phase
fenpod vm-screenshot --vm-name fenpod-vm-arm64 --label desktop-ref
fenpod install-phase capture-reference \
  --phase desktop \
  --from-screenshot ~/.fenpod/qemu/fenpod-vm-arm64/screenshots/latest.png \
  --image-manifest-id win11-client-arm64 \
  --locale en

# Classify current VM or a PNG
fenpod install-phase classify fenpod-vm-arm64
```

Logs: ``install-boot.log`` lines like ``install-phase: visual phase=desktop conf=0.92 …``.

### Adding templates for a new Windows release

1. Add or confirm ``image_manifest_id`` in ``image-manifest.json``.
2. Run a from-scratch install; capture references at each known phase.
3. Either keep under ``~/.fenpod/install-phase-templates/`` or copy into
   ``share/install-phase-templates/<locale>/<id>/`` and extend ``manifest.yaml``.
4. Run ``./scripts/run-tests.sh --go-host`` (Go install-phase classifier tests) and, with Fenpod Pro, ``fenpod install-phase classify --png <capture.png>`` against the captured PNGs.

### Manual screenshots (always available)

### Using screenshots today (manual)

While classifier work is pending:

```bash
# One-shot capture
fenpod vm-screenshot --vm-name fenpod-vm-arm64 --label debug

# During automate, screenshots land automatically under:
ls -lt ~/.fenpod/qemu/fenpod-vm-arm64/screenshots/

# Compare with install-boot.log tail
tail -20 ~/.fenpod/qemu/fenpod-vm-arm64/install-boot.log
```

If disk plateau fires but the latest PNG shows a **desktop**, treat it as a policy bug (guest-alive gate should defer — if it did not, file the screenshot + log).

---

### UEFI boot screen: Boot0002 failed, Boot0001 USB (boot loop)

On ARM64 ``virt`` + pflash you may see:

```text
BdsDxe: failed to load Boot0002 "UEFI Misc Device" from PciRoot(0x0)/Pci(0x1,0x0): Not Found
BdsDxe: loading Boot0001 "UEFI QEMU USB HARDDRIVE …" from …/USB(0x2,0x0)
```

| Entry | Meaning |
|-------|---------|
| **Boot0002** | Virtio system disk — **empty** at install start, so "Not Found" is normal until Windows is copied |
| **Boot0001** | Repacked **install ISO** on USB — setup should start here |

**Common regression:** a repack built from another `fenpod-arm64-install-*.iso` instead of the retail ISO in `iso-drop/`. Check the `.iso.meta.json`: `source_iso` must point at your **Microsoft** image, not `fenpod-arm64-install-….iso`. Delete all `fenpod-arm64-install-*.iso*` and reinstall.

If the screen **repeats in a loop** after WinPE has copied files, confirm install handoff is enabled (default): `install-boot.log` should show `install-handoff: spawned detached worker`. To disable: `FENPOD_QEMU_INSTALL_HANDOFF=0`. Host log: `~/.fenpod/qemu/<VM>/install-boot.log`.

**"The computer restarted unexpectedly" during setup:** on Apple Silicon, setup often warm-reboots without a QMP SHUTDOWN. The handoff worker **defers** (does not stop QEMU mid-reboot) and relaunches disk-only after **guest SHUTDOWN/POWERDOWN**, **UEFI stall fast path** (disk stable ~90s after **600s** defer when copy peak ≥ adaptive min), **adaptive warm disk plateau** (peak-based threshold, default floor **12** GiB, unchanged **300s** after **600s** defer), or **force cap** (~17 min after defer). Stopping QEMU on RESET alone — or handoff while **specialize/desktop** is running — causes this setup error. Look for `warm reboot defer`, `UEFI boot-manager stall`, `disk plateau after`, or `force handoff after` in `install-boot.log`. See [Install phase detection](#install-phase-detection-today-and-reliability-gaps) for why disk plateau alone is insufficient.

**UEFI "Start boot option" / boot manager (install stuck, agent timeout):** after warm reboot, Windows may sit at the UEFI boot menu while the **install USB is still attached**. The handoff worker records copy peak in `.fenpod-install-handoff-peak-disk` and uses `peak * 0.88` so **~10.7 GiB** ARM copies still disk-only relaunch (do not wait for a 12 GiB floor). TCP-open on `:18080` is **not** “guest up” — host recovery requires agent HTTP ready (or `handoff-safe`) before preferring **soft QMP eject**. **`automate`** runs host recovery (`maybe_recover_stalled_install_handoff`) when stall indicators fire. Disable host recovery only when debugging: `FENPOD_QEMU_INSTALL_HANDOFF_HOST_RECOVERY=0`. Disable warm-plateau path: `FENPOD_QEMU_INSTALL_HANDOFF_WARM_PLATEAU=0`.

**BCD / `setuperr.log` (`c000000f`, `Failed to add system store`):** often a small EFI partition on QEMU. Unattended installs bump EFI from 100MB to 260MB in `fenpod-unattend-injected.xml`. After changing unattend, delete `fenpod-arm64-install-*.iso*` in `windows-vm/cache/`, destroy the VM disk, and `fenpod create-vm` again.


### Setup visibility (agent era)

During install, use **`fenpod watch-setup --vm-name <VM>`** on the host to poll:

- QEMU install handoff state (`install-boot.log`, handoff markers)
- Guest **push** events on artifact HTTP (`handoff-safe` → `artifact-progress/install-handoff-guest.jsonl`)
- Agent **`GET /v1/info`** (`setupPhase`, `installHandoffHint`) and strong **`GET /v1/ready`** (503 until bootstrap markers exist)

On the guest, **`fenpod-agent watch-setup`** (or the service setup reporter) POSTs phase progress and `handoff-safe` to `http://10.0.2.2:18765`. The **`handoff-safe` push is informational** (TUI + guest-alive detection); it does **not** trigger disk-only relaunch — guest push during warm reboot caused "unexpected restart" errors when it authorized SIGTERM too early.

### Guest agent hot upgrade (no scratch reinstall)

After at least one **from-scratch** install with a current `FENPOD_AGENT_BINARY` baked into the provisioning ISO, iterate on the Go agent without rebuilding the VM:

```bash
export FENPOD_AGENT_USE_TASKS=1
export FENPOD_PROJECT_DIR="$PWD/projects/test"
./scripts/upgrade-guest-agent.sh          # builds dist/ if needed, stages + fenpod.agent-upgrade task
fenpod project state apply --guest        # resume catalog / gate work
```

Flow: host stages `fenpod-agent-upgrade.exe` via agent file API → `fenpod.agent-upgrade` spawns detached `upgrade --source …` on the guest → service stop/copy/restart. **Simulated tests** run during `packages/fenpod-agent/scripts/build.sh` (Go) and in the Go host tests (`./scripts/run-tests.sh --go-host`, stateful HTTP fake).

Agent reboot protocol for catalog apply: **`POST /v1/reboot`** → host polls **`/v1/ready`** after the cycle.

### Artifact HTTP (guest `10.0.2.2:18765`)

The Go host serves artifact HTTP **in-process** (`packages/fenpod/internal/artifact`): apply pipelines acquire one shared listener and keep it up for the whole `fenpod automate` / `project up` / apply run; a healthy listener that cannot serve the workspace root is replaced. (The Python host used a detached `artifact_http_serve` worker; that is gone.)

- Started by the `fenpod` command that needs it; stopped when the last user releases it (the command exits)
- Disable: `FENPOD_ARTIFACT_HTTP=0`

If guest `artifact.fetch` gets *connection refused* to `10.0.2.2:18765`, nothing is listening on the host — re-run the `fenpod` command that drives the guest (e.g. `project up --apply-guest`) and keep it running while the guest fetches.

### Guest logs (if something fails)

| Log | Purpose |
|-----|---------|
| `C:\ProgramData\fenpod\logs\install-catalog-plan-initial.log` | VC++ / ISO catalog steps |
| `C:\Provisioning\fenpod\setupcomplete.log` | Agent bootstrap, RDP, virtio, catalog summary |
| `C:\ProgramData\fenpod\logs\unattended-install.log` | specialize / `fenpod-stage` |


## Interactive desktop (RDP)

Remote Desktop is enabled via **unattend** (Terminal Services + specialize `reg.exe`), **FirstLogon**, and **SetupComplete**. After setup, connect with your OS RDP client to **`localhost:3389`** (credentials: `VM_USER` / `VM_PASSWORD`, or values in `launch-spec.json`). Clipboard redirection is handled by the RDP client, not SPICE.

ARM64 QEMU launch uses **ramfb**. Host window: **Cocoa** on macOS, **GTK** on Linux (when a GUI session exists). Default zoom is **2×** via `FENPOD_QEMU_ZOOM` where a display is available (QEMU only supports stretch-to-window, not a true integer scaler — see table). Graphical launches skip `-daemonize`. Headless Linux keeps `-display none` + daemonize. Use **RDP** (`127.0.0.1:3389`) for desktop + clipboard once the guest is up. If you see QEMU **"Display output is not active"**, prefer RDP, or you previously had virtio-gpu enabled — restart without `FENPOD_QEMU_ENABLE_VIRTIO_GPU`.

Window resize for `FENPOD_QEMU_ZOOM≥2`: macOS AppleScript/`System Events` (Accessibility may be required); Linux **xdotool** or **wmctrl** if installed.

**macOS window and App Nap:** macOS slows a program down once its window is hidden or covered (App Nap), and with it the whole VM: a build took about an hour instead of about 20 minutes. QEMU has no option against this, so Fenpod turns App Nap off for QEMU in your macOS settings before it opens the window. The setting stays and also applies to QEMU started by other programs. A value you set yourself is kept:

```sh
# Back to the macOS default (Fenpod turns App Nap off again when it next opens a window)
defaults delete qemu-system-aarch64 NSAppSleepDisabled
# Keep App Nap on for QEMU
defaults write qemu-system-aarch64 NSAppSleepDisabled -bool NO
```

`FENPOD_QEMU_ZOOM=off` runs the VM without a window; App Nap then plays no part and the setting is not touched. `fenpod vm-screenshot` shows the screen in both cases.


### RDP feels slow on localhost

RDP is **not** the same path as the QEMU window:

| Path | What happens |
|------|----------------|
| **QEMU window** (`-display cocoa` + ramfb) | Guest framebuffer → host window (low latency) |
| **RDP to `127.0.0.1:3389`** | Guest desktop → **encode** (often software on ARM VMs) → TCP → Windows App **decode** on the Mac |

Even on loopback you pay **encode/decode + protocol** cost. Win11 ARM64 guests without a working GPU driver also paint the desktop slowly, which hurts RDP more than a raw framebuffer.

**Windows App (Mac) — do this per PC:**

1. Edit the PC → **Display** → lower resolution (e.g. 1920×1080 or smaller); avoid “full screen” on a huge Retina canvas.
2. **Display** → color depth **High (16 bit)** if offered (large bandwidth win).
3. **Devices & Audio** → disable printers, drives, and other redirection you do not need.
4. Prefer **LAN / quality** preset over “automatic” if the UI offers it (reduces adaptive throttling).

**Guest (applied by `Enable-FenpodRemoteDesktop.ps1` on SetupComplete / FirstLogon):** disable wallpaper/themes for RDP, enable perf policy, turn off Win11 network-detect stalls, optional H.264 (AVC) when the client negotiates it.

**Local UI:** `FENPOD_QEMU_ZOOM=2` by default when a GUI is available (Cocoa/GTK). Headless: `FENPOD_QEMU_ZOOM=off` or `FENPOD_QEMU_DISPLAY=none`. Keep RDP for desktop + paste.

**VM resources:** raise `memory_mb` / `cpus` in project state if the guest is CPU-starved during RDP.


Existing VMs created before RDP was added pick up the **3389** forward automatically when `launch-spec.json` is loaded (missing rules are merged). Re-run SetupComplete or recreate the VM if Remote Desktop was never enabled in the guest.

## Other hypervisors

QEMU is the only supported hypervisor (`runtime.hypervisor: qemu`, the default). The earlier second backend was removed; any other value is reported as "Only QEMU is supported".

## Unattended install diagnostics (guest)

During QEMU unattended install, check these logs (Shift+F10 → `cmd` while setup is running):

| Log | Contents |
|-----|----------|
| `C:\ProgramData\fenpod\logs\unattended-install.log` | specialize staging (`fenpod-stage.cmd`; avoid redirecting PS stdout to this file) | (`fenpod-stage.cmd` / `Stage-FenpodProvisioning.ps1`) |
| `C:\Provisioning\fenpod\setupcomplete.log` | SYSTEM SetupComplete (catalog, agent bootstrap, virtio guest) |
| `C:\Windows\Panther\setuperr.log` | Windows Setup errors (invalid unattend, specialize failures) |
| `C:\Windows\Panther\setupact.log` | Verbose Windows Setup trace |

Unattend hooks use **short** `RunSynchronous` paths (<= 259 chars) that call scripts on the install USB — never inline `powershell -EncodedCommand` in `Autounattend.xml`.
