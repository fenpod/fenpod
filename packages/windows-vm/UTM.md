# UTM (QEMU) — optional path (Fenpod / tardocValidator)

This repo **automates QEMU** via **`fenpod`** (`automate`, `create-vm`, …); see **[`README.md`](README.md)** and **[`docs/qemu.md`](../../docs/qemu.md)**.

**Fenpod QEMU (opt-in):** set `runtime.hypervisor: qemu` in project state or run `fenpod quickstart --hypervisor qemu`. See [dual-backend history](../../docs/architecture/dual-backend-history.md). When QEMU reaches parity, prefer that over manual UTM.

Use this file only if you run **Windows 11 ARM64** under **UTM** (GUI) on Apple Silicon instead of Fenpod QEMU.

Official docs: [UTM](https://getutm.app/), [Windows guest tools](https://docs.getutm.app/guest-support/windows/), [SPICE WebDAV sharing](https://docs.getutm.app/settings-qemu/sharing/).

1. **VM** — QEMU backend, **Windows 11 ARM64**, install **Windows Guest Tools** (SPICE); enable **SPICE WebDAV** shared directory and point it at your **repository root** on the Mac. In the guest, run **`map-drive.bat`** if the share does not appear (see UTM docs).
2. **Network** — Port forwarding from macOS to the guest needs **Emulated VLAN** mode and a rule **host `34228` → guest `34228`** (TCP). See [UTM port forwarding](https://docs.getutm.app/settings-qemu/devices/network/port-forwarding/). *Shared Network* alone may not expose guest ports on `127.0.0.1` the same way.
3. **Provision** — Run **`packages/sumex-ref-env/provision-sumex-prerequisites.ps1`** elevated once (VC++ + 32-bit ACE for all Jet validators), from the WebDAV drive or a copy. **`provision-tardoc.ps1`** in that folder calls the same script.
4. **Start validator** (Fenpod Pro pack, `projects/sumex-tardoc-reference/`) — In the guest, with **`Z:`** (example) as the mapped repo root:

   ```powershell
   $env:TARDOC_REPO_ROOT = 'Z:\'
   powershell -ExecutionPolicy Bypass -File Z:\projects\sumex-tardoc-reference\scripts\start-validator.ps1 -Install
   powershell -ExecutionPolicy Bypass -File Z:\projects\sumex-tardoc-reference\scripts\start-validator.ps1
   ```

   Or use **`-RepoRoot 'Z:\'`** on **`start-validator.ps1`**.

5. **Host tests** — If **34228** is forwarded:  
   `export TARDOC_VALIDATOR_BASE_URL=http://127.0.0.1:34228/tardocValidatorServer100`  
   then **`fenpod tardoc-validate --integration-only`** (Fenpod Pro) from the repo. Otherwise use the guest’s IP in that URL.

**Note:** On UTM you run **`start-validator.ps1`** inside Windows yourself (or Task Scheduler); Fenpod uses **fenpod-agent** on QEMU.
