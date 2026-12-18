# `bin/` — local artefacts (never published)

This directory keeps **machine-local** outputs for the **optional Sumex example workload**. **Fenpod never distributes Sumex validator binaries** — not in git, not in release binaries. **Do not commit** the ignored subtrees; reproduce them only if you are entitled to download from Sumex.

| Path | Git | How to populate |
|------|-----|-------------------|
| **`sumex-staging/`** | ignored | **Your** Sumex **`*.exe`** downloads (example workload only): **`fenpod download-sumex`** or **`Download-SumexValidators.ps1`** → **`staging-manifest.json`**. |
| **`*_silent_install/`** | ignored | Windows (elevated): **`packages/sumex-ref-env/Install-SumexValidators.ps1`** after staging installers — unpacks into **`bin/<product>_silent_install/`**. |
| **`wine-syswow64-extras/`** | only **`.gitkeep`** tracked | Optional Wine extras for experimental unpack paths (see orchestrator docs). |

Canonical instructions: [`packages/sumex-ref-env/README.md`](../packages/sumex-ref-env/README.md).

**Host `fenpod` CLI:** install with [`./install.sh`](../install.sh) (see [`packaging/README.md`](../packaging/README.md); not into `bin/` — CLIs land on **`~/.local/bin`**).
