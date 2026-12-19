# Fenpod

*Fenpod (say FEN-pod): **fen-** from *fenêtre* / *Fenster* / *finestra* (window), plus **pod**, a disposable unit.*

**Windows testing, the UNIX way.** **Fenpod** is a **CLI-first** tool to create and manage **disposable local Windows environments** on **macOS and Linux** — for installer testing, GUI debugging, cross-platform builds, and automation — without cloud VMs or manual hypervisor wrangling. You drive it with the **`fenpod`** CLI ([**`fenpod`**](https://github.com/fenpod/fenpod) on GitHub).

**Documentation:** [https://fenpod.com](https://fenpod.com) — **[Getting started](https://fenpod.com/onboarding)** · [Install](https://fenpod.com/install) · [Windows ISO](https://fenpod.com/windows-iso) (before any VM). Canonical sources: [`docs/onboarding.md`](docs/onboarding.md), [`docs/windows-iso.md`](docs/windows-iso.md), [`packaging/README.md`](packaging/README.md). Maintainer docs: [`docs/BRANDING.md`](docs/BRANDING.md), [`docs/architecture/`](docs/architecture/), [`RELEASING.md`](RELEASING.md).

### Quick start

**The host CLI is a single Go binary** (`packages/fenpod`). Repo checkout: `./scripts/fenpod` (auto-builds `bin/fenpod`). Install: `./install.sh` (Go binary — built from the checkout or downloaded from GitHub Releases — plus qemu/xorriso/p7zip when missing; `--skip-host-tools` for CI) or Homebrew `packaging/homebrew/fenpod-go.rb` (from a local tap, see `packaging/README.md`). No Python is required: the Python host was removed on 2026-11-17 ([python-host-deprecation.md](docs/architecture/python-host-deprecation.md)).

```bash
./install.sh                       # CLI + qemu/xorriso/p7zip when missing
fenpod quickstart
fenpod project up --from-scratch   # after Windows ISO (see onboarding)
```

Install options and prerequisites: **[Getting started](docs/onboarding.md)** · **[Install](packaging/README.md)**.

### What you can do

| Use case | How Fenpod helps |
|----------|------------------|
| **Installer / app testing** | Disposable Windows guests; scriptable lifecycle from your terminal |
| **GUI debugging** | Local VM with shared folders — not headless CI runners |
| **Cross-platform dev** | Stay on macOS/Linux; add Windows only when needed |
| **Sensitive / regulated work** | Local-first — datasets stay on your machine |
| **Reproducible stacks** | Signed [catalog](docs/catalog.md), declarative `state/target.yaml`, resumable downloads |


**Guest automation:** fenpod-agent on NAT `:18080` (structured Go tasks by default via `FENPOD_AGENT_USE_TASKS=1`). See [agent ↔ PS migration policy](docs/architecture/agent-ps-migration.md).

**Host requirement:** **QEMU** on macOS and Linux (`runtime.hypervisor: qemu`) — see [`docs/qemu.md`](docs/qemu.md).

---

## Example workload: Sumex / TARDOC (not part of the core product)

**Fenpod’s core product** is **disposable local Windows VMs** (QEMU, catalog, declarative state) — the **Community** edition (Apache-2.0). Generic projects: [`projects/dev-minimal`](projects/dev-minimal), [`projects/e2e-test`](projects/e2e-test). See [editions](docs/architecture/editions.md).

**Sumex / TARDOC** (Swiss tariff validators) is an example workload shipped as a **Fenpod Pro** pack. In this repository `projects/sumex-tardoc-reference`, `projects/sumex-validators-full`, `projects/tardoc-engine`, `packages/sumex-ref-env` and `packages/tardoc-engine` are stub READMEs only; the packs are in the private Pro overlay. Sumex validator binaries are never distributed by this project — see [licenses](docs/licenses.md).

**Generic Windows dev (Community):** [Track D](docs/onboarding.md#track-d-generic-windows-dev-vm), **`projects/dev-minimal`**.

### Generic Windows dev (primary VM use case)

The default path is **not** Sumex: **QEMU + unattended Windows + shared repo** for **.NET**, **Rust**, installer testing, and your own apps (`fenpod guest-recipe dotnet` / `rust`, or **`fenpod project up --project projects/dev-minimal --from-scratch`**). See [Getting started — Track D](docs/onboarding.md#track-d-generic-windows-dev-vm) and [`packages/windows-vm/README.md`](packages/windows-vm/README.md).

---

## Repository layout

| Path | Purpose |
|------|---------|
| [`projects/`](projects/) | All **`fenpod.toml`** workspaces — see [`projects/README.md`](projects/README.md) (generic dev, e2e; the Sumex/TARDOC example projects are Fenpod Pro packs, stub READMEs here). |
| [`LICENSE`](LICENSE) | **Apache License 2.0** (verbatim **`LICENSE-2.0`** text). **Copyright 2026 Inoyu** — see **[`NOTICE`](NOTICE)**. |
| [`NOTICE`](NOTICE) | **Apache-2.0** attribution file (**Copyright 2026 Inoyu**) with third-party notices (Tailwind CSS, Go dependencies). |
| [`RELEASING.md`](RELEASING.md) | **Versioning, tags, and Go release binaries** (`dist/fenpod-host/`). |
| [`packaging/README.md`](packaging/README.md) | **`./install.sh`** (curl or clone; → `packaging/install.sh`), release binaries, **Homebrew**. **QEMU / p7zip required for VMs**. [docs site **/install**](https://fenpod.com/install). |
| [`fenpod/fenpod-site`](https://github.com/fenpod/fenpod-site) (separate repository) | **VitePress** site published at **https://fenpod.com/**. It copies the canonical docs from this repository at build time (`npm run sync-docs`), so edit them here. |
| [`docs/onboarding.md`](docs/onboarding.md) | **Start here** — paths, prerequisites, ordered steps ([**/onboarding**](https://fenpod.com/onboarding)). |
| [`docs/windows-iso.md`](docs/windows-iso.md) | **Before any VM** — choose, download, place the Windows `.iso` ([**/windows-iso**](https://fenpod.com/windows-iso)). |
| [`docs/e2e-local.md`](docs/e2e-local.md) | **Local VM e2e** — tiered Go gates via [`scripts/e2e-qemu-local.sh`](scripts/e2e-qemu-local.sh). |
| [`docs/BRANDING.md`](docs/BRANDING.md) | **Fenpod** product name, CLI, packages, **`FENPOD_*`** env vars (maintainer; in-repo). |
| [`docs/architecture/README.md`](docs/architecture/README.md) | **Risks, ADRs**, and pointers to package READMEs (maintainer; in-repo). |
| [`packages/fenpod/`](packages/fenpod/) | **Go host CLI** (`fenpod`) — the only host CLI (`./scripts/fenpod`, `./scripts/build-fenpod.sh` → `bin/fenpod`, `install.sh`). Schemas/signing keys in `packages/fenpod/share/`. |
| [`packages/fenpod-agent/`](packages/fenpod-agent/) | **Go guest agent** (`fenpod-agent.exe`) — NAT `:18080`. |
| [`packages/fenpod-core/`](packages/fenpod-core/) | Shared Go module (catalog, protocol, license, progress). |
| [`packages/tardoc-engine/`](packages/tardoc-engine/) | **Fenpod Pro** example workload (TARDOC spec and checks, **`fenpod tardoc-validate`**) — a stub README in this repository. |
| [`packages/fenpod/internal/project/testdata/e2e-mono/`](packages/fenpod/internal/project/testdata/e2e-mono/) | Go test fixture — single-share **`fenpod.toml`** workspace for **`project validate`** / loader tests. |
| [`packages/sumex-ref-env/`](packages/sumex-ref-env/) | **Fenpod Pro** example workload (Sumex download/install helpers and guest scripts) — a stub README in this repository. **No Sumex `.exe` in the repo or in releases**. |
| [`packages/windows-vm/`](packages/windows-vm/) | Guest-side assets for the **QEMU** workflow: ISO drop and cache, image manifest, public catalog, unattended template, guest recipes (**`windows-vm/recipes/`**). See [`packages/windows-vm/README.md`](packages/windows-vm/README.md). |
| [`examples/`](examples/) | Example **state** YAML (`examples/state/`) and catalog snippets (`examples/catalog/`). |
| [`packages/windows-vm/contrib/extract-installshield/`](packages/windows-vm/contrib/extract-installshield/) | Experimental Dockerfile (Wine) from the Sumex example workload, for unpacking an InstallShield installer; not used by the `fenpod` commands (not a substitute for Windows + Jet/ACE). |
| [`bin/`](bin/) | **Gitignored, never published:** the locally built **`bin/fenpod`**; for the Sumex example (Fenpod Pro), **`bin/sumex-staging/`** (Sumex **`*.exe`** you download under your licence) and **`bin/*_silent_install/`**. Not part of Fenpod releases. See [`bin/README.md`](bin/README.md). |

---

## Getting started

Use the guides below in order for your goal. The README stays a **map**; step-by-step detail lives on the docs site and in-repo sources.

| Step | Guide | When |
|------|--------|------|
| 1 | **[Getting started](docs/onboarding.md)** ([site](https://fenpod.com/onboarding)) | Always first — pick a track (contributor, CLI-only, **generic dev VM**, catalog-driven VM; the Sumex example and parity tracks need Fenpod Pro). |
| 2 | **[Install](packaging/README.md)** ([site](https://fenpod.com/install)) | Put the `fenpod` Go binary on your PATH (curl / clone / Homebrew); also installs qemu/xorriso/p7zip when missing unless `--skip-host-tools`. |
| 3 | **Install QEMU** | **Mandatory** for any VM (`automate`, `create-vm`, …). See [`docs/qemu.md`](docs/qemu.md). |
| 4 | **[Windows installation ISO](docs/windows-iso.md)** ([site](https://fenpod.com/windows-iso)) | **Mandatory** for VM tracks — match host CPU; client ISOs → **Windows 11 Pro**. |
| 5 | **`fenpod setup-host`** then **`fenpod automate`** or **`fenpod manual`** | Verifies host + QEMU; then run the pipeline — **Track D** (generic dev) or **Track C** (optional Sumex example, Fenpod Pro). |

### Quick commands (contributor checkout)

**Go 1.25+** required (no Python). From the repo root:

```bash
./scripts/build-fenpod.sh                # → bin/fenpod (or just use ./scripts/fenpod, which auto-builds)
./scripts/run-tests.sh                   # all offline suites (Go agent + host + smoke + TARDOC when Pro)
# or quick iteration:
./scripts/run-tests.sh --quick           # Go fenpod-agent + Go host tests only
./scripts/ci-local.sh --parallel         # the GitHub CI Linux jobs, locally (clean checkout, CI's Go)
./scripts/fenpod version
```

**VM track (QEMU + ISO mandatory first):**

```bash
fenpod image recommend                        # ISO_MANIFEST_ID for this host (see windows-iso.md)
fenpod image guide --format full          # platform + Pro edition notes
fenpod image resolve-index /path/to.iso # confirm Windows 11 Pro on client ISOs
fenpod setup-host --install
fenpod project up --project projects/dev-minimal --from-scratch   # generic dev guest (recommended default)
# Sumex/TARDOC example workload (Fenpod Pro pack; needs the Pro overlay, the project is a stub here):
# fenpod project up --project projects/sumex-tardoc-reference --apply-guest
```

**Operator reference:** `fenpod manual` · **CI / offline-only (not for VMs):** `FENPOD_SKIP_QEMU_CHECK=1 fenpod setup-host --skip-qemu-check`

---

## Documentation map

| Document | Audience |
|----------|----------|
| [`docs/onboarding.md`](docs/onboarding.md) | **Start here** — paths, prerequisites, ordered steps. |
| [Fenpod website](https://fenpod.com) | Use cases, comparison with other tools, Fenpod Pro. |
| [`docs/windows-iso.md`](docs/windows-iso.md) | **Before any VM** — host platform matrix, download steps, **Windows 11 Pro** on client ISOs. |
| [`packages/windows-vm/README.md`](packages/windows-vm/README.md) | Guest assets for QEMU automation, guest recipes, logs. |
| [`projects/README.md`](projects/README.md) | Projects in this repository, and which ones are Fenpod Pro packs (stub READMEs here). |
| [`packaging/README.md`](packaging/README.md) | **curl / clone / Homebrew** install of the Go binary ([docs site **/install**](https://fenpod.com/install)). |

---

## Licence and data

Official tariff annexes and OTMA drops are subject to **Swiss federal / OTMA** terms of use. **Sumex validator binaries are not distributed by Fenpod** — you must obtain and license them from Sumex. Use evaluation Windows images and any third-party software only as permitted by Microsoft, Sumex, and your agreements.
