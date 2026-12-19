# `bin/` — local artefacts (never published)

Everything here except this file and `wine-syswow64-extras/.gitkeep` is **gitignored** and never part of a release.

| Path | Git | What it is |
|------|-----|------------|
| **`fenpod`**, **`fenpod-*`** | ignored | The host CLI you build from this checkout with `./scripts/build-fenpod.sh` (or `./scripts/fenpod`, which builds it on first use). |
| **`sumex-staging/`** | ignored | Sumex example workload (**Fenpod Pro**): the Sumex `*.exe` installers **you** download under your own licence, plus `staging-manifest.json` (`fenpod sumex-staging write|verify`, Pro). |
| **`*_silent_install/`** | ignored | Sumex example workload (**Fenpod Pro**): unpacked installers. |
| **`wine-syswow64-extras/`** | only **`.gitkeep`** tracked | Optional DLLs for the experimental Wine image in [`packages/windows-vm/contrib/extract-installshield/`](../packages/windows-vm/contrib/extract-installshield/) (Sumex example). |

**Fenpod never distributes Sumex validator binaries** — not in git, not in release binaries. The scripts that fill the Sumex folders belong to the Fenpod Pro pack; this repository only has a stub README for it ([`packages/sumex-ref-env`](../packages/sumex-ref-env/README.md)). See [licenses](../docs/licenses.md).

**Installed `fenpod` CLI:** [`./install.sh`](../install.sh) puts the binary on **`~/.local/bin`**, not into `bin/` (see [`packaging/README.md`](../packaging/README.md)).
