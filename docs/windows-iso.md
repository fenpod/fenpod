---
title: Windows installation ISO
description: How to choose, download, and place the correct Windows ISO for Fenpod and QEMU.
outline: deep
editLink: https://github.com/fenpod/fenpod/edit/main/docs/windows-iso.md
---

# Windows installation ISO

Before **`fenpod create-vm`** or **`fenpod automate --from-scratch`**, you need:

1. **QEMU 7.2+** installed on the host (**mandatory** — Fenpod does not install it; see [Getting started — QEMU](https://fenpod.com/onboarding#qemu-mandatory-for-vm-tracks)).
2. A **Windows installation ISO** (or, for some manifest entries, a QEMU **`.ova` zip**) that matches your **host CPU**. This page is the canonical guide for **retrieving and placing** that image.

**Not covered here:** the secondary **provisioning ISO** built by **`fenpod build-provisioning-iso`** (guest scripts and Sumex payloads). See [ADR 0001 — Provisioning ISO ownership](https://github.com/fenpod/fenpod/blob/main/docs/architecture/adr/0001-provisioning-iso-ownership.md) (in-repo).

**Related:** [Getting started](https://fenpod.com/onboarding) (full VM tracks) · [Install](https://fenpod.com/install) · [windows-vm README](https://github.com/fenpod/fenpod/blob/main/packages/windows-vm/README.md) (VM troubleshooting).

---

## Choose the right image first

QEMU only runs guests whose **CPU architecture matches the host**. Identify your **host OS + CPU** (run `uname -s` and `uname -m`, or `fenpod image recommend --json`), then pick **one row** below.

### Host platform matrix

| Host OS | Host CPU | Guest architecture | Primary use case | Recommended manifest id | ISO to download |
|---------|----------|-------------------|------------------|-------------------------|-----------------|
| **macOS** | **Apple Silicon** (M1–M4), `arm64` | **ARM64** | Dev VM, Sumex on ARM guest | `win11-client-arm64` | **Windows 11 ARM64** (multi-edition → **Pro**) |
| **macOS** | **Intel**, `x86_64` / `amd64` | **x64 (amd64)** | Sumex reference parity | `ws2022-eval-x64` | **Windows Server 2022 Evaluation x64** |
| **macOS** | **Intel**, `x86_64` / `amd64` | **x64 (amd64)** | Generic dev (`.NET`, Rust, no Sumex) | `win11-client-x64` | **Windows 11 x64** (multi-edition → **Pro**) |
| **Linux** | **x86_64** / `amd64` | **x64 (amd64)** | Sumex reference parity | `ws2022-eval-x64` | **Windows Server 2022 Evaluation x64** |
| **Linux** | **x86_64** / `amd64` | **x64 (amd64)** | Generic dev | `win11-client-x64` | **Windows 11 x64** (multi-edition → **Pro**) |
| **Linux** | **aarch64** / `arm64` | **ARM64** | Dev VM, Sumex on ARM guest | `win11-client-arm64` | **Windows 11 ARM64** (multi-edition → **Pro**) |

**Do not use on any host:**

| Wrong ISO | Why |
|-----------|-----|
| **x64** Server/client (`*x64FRE*`, Server eval) on **Apple Silicon** or **Linux arm64** | QEMU on ARM hosts **cannot** run x64 Windows guests — `create-vm` fails. |
| **ARM64** Windows on **Intel Mac** or **Linux amd64** | Guest arch must match host. |
| **Windows 11 Home** (when Pro is available in the same ISO) | Developer tooling and our unattended install target **Pro** — see below. |

`fenpod image recommend` picks a default id for **this machine** (on **amd64** often Server eval for the optional Sumex example; Win11 ARM64 on **arm64**). For **generic dev** on Intel Mac / Linux x86_64, prefer **`win11-client-x64`** via **`ISO_MANIFEST_ID`** or **`iso-recommendations.json`**.

**Why Sumex vs dev SKU:** **tardocValidator** is **32-bit x86**; on **amd64** hosts, **Windows Server x64 eval** + WOW64 is closest to typical server deployments. On **arm64** hosts only **Windows 11 ARM64** boots; validators run under **x86 emulation** inside that guest.

**Licensing:** Use only Microsoft images you are **entitled** to run (evaluation, Visual Studio subscription, or other programmes). ISOs are **not** redistributed by this repository.

---

## Windows edition: use Pro (developer workloads)

For **Windows 10/11 client** ISOs (all **`win11-client-*`** entries and multi-edition retail/eval images), you should install **Windows Pro**, not **Home**:

| Reason | Detail |
|--------|--------|
| **Developer features** | Hyper-V (where applicable on guest arch), Group Policy, BitLocker, and other Pro capabilities used by many dev stacks. |
| **Unattended install** | **`fenpod create-vm`** and **`fenpod image resolve-index`** use QEMU **`unattended detect`** to select **Windows 10/11 Pro** when the ISO lists multiple consumer editions. |
| **Recipes** | Guest **`fenpod guest-recipe dotnet`** / **`rust`** assume a full desktop Pro-class environment (winget, SDKs). |

**How Pro is chosen:**

```bash
fenpod image resolve-index /path/to/your.iso
```

Run this before **`create-vm`** on multi-edition ISOs, or rely on **`create-vm`** / **`automate`** (they call the same logic). Override only if you intentionally need another edition: **`export WINDOWS_IMAGE_INDEX=<n>`**.

**Windows Server eval** (`ws2022-eval-x64`) is a different SKU: choose **Server with Desktop Experience** at install time for ACE/VC++ installers — used by the **optional Sumex/TARDOC example**, not generic dev. For **dev-minimal** / desktop tooling on **amd64**, prefer **`win11-client-x64`** + **Pro** instead of Server.

---

## Recommended workflow (with `fenpod`)

Use this order the first time you set up a VM. You need the **`fenpod`** CLI ([Install](https://fenpod.com/install) or [onboarding Track A](https://fenpod.com/onboarding#track-a-contributor-clone-and-tests-no-vm)) and a clone of this repo (for `image-manifest.json`).

### 1. Ensure the manifest exists

From the repo root:

```bash
# Creates image-manifest.json from the example if missing (automate does this too)
test -f packages/windows-vm/image-manifest.json || \
  cp packages/windows-vm/image-manifest.example.json \
     packages/windows-vm/image-manifest.json
```

### 2. Ask which image fits this machine

```bash
fenpod image recommend
# machine-readable id only:
fenpod image recommend --format json   # read "recommended_id"
```

Note the suggested **`ISO_MANIFEST_ID`** (for example `ws2022-eval-x64` or `win11-client-arm64`).

Optional: copy **`iso-recommendations.example.json`** to **`iso-recommendations.json`** beside the manifest to pin ids per **`host_os:host_arch`**:

| Key | Typical host |
|-----|----------------|
| `darwin:arm64` | macOS Apple Silicon |
| `darwin:amd64` | macOS Intel |
| `linux:amd64` | Linux x86_64 |
| `linux:arm64` | Linux aarch64 |

Example: point **`darwin:amd64`** at **`win11-client-x64`** for Intel Mac dev VMs while keeping **`ws2022-eval-x64`** as the default from **`fenpod image recommend`** for Sumex work.

### 3. Download or print official instructions

> **Microsoft's terms apply.** Windows ISOs come straight from Microsoft's own download
> pages; Fenpod never hosts or redistributes Windows media. By downloading (in the browser or
> with `fenpod image download`) you accept Microsoft's terms for that download and for the
> Windows licence you install (evaluation, or your own licence/product key).

**Manifest URLs** are published with the docs site so Microsoft CDN/fwlink changes can ship without a new CLI release:

- **URL:** `https://fenpod.com/image-manifest.json`
- **`fenpod image download`** and **`fenpod image download-recommended`** fetch this manifest by default (cache: `.cache/fenpod/image-manifest.json`), then fall back to **`packages/windows-vm/image-manifest.json`** when offline.
- **`fenpod image fetch-manifest`** — refresh the cache (and **`--write-local`** to update the repo copy).
- **`--local-manifest`** — skip the published manifest; **`FENPOD_SKIP_REMOTE_IMAGE_MANIFEST=1`** — same via env.

**Automated download** (when the manifest entry has a real `url`, not `REPLACE_…`):

```bash
export ISO_MANIFEST_ID=ws2022-eval-x64   # use the id from step 2
fenpod image download "$ISO_MANIFEST_ID"
# or in one step:
fenpod image download-recommended
```

**Windows 11 (`win11-client-*`) and Microsoft's bot protection.** Windows 11 retail ISOs come from Microsoft's software-download picker, which hands out a temporary CDN link (valid about 24 hours). `fenpod image download` calls the picker API directly. When Microsoft's bot protection ("Sentinel") rejects that, paste the link from your own browser with `--manual`, or download the ISO yourself and register it with `fenpod image local use`; Fenpod still downloads and verifies the ISO. **Fenpod Pro** adds a browser fallback: it retries automatically with a headless Chrome/Chromium (check with **`fenpod image install-browser`**, override with **`FENPOD_CHROME_PATH`**) and offers `--interactive` (a visible browser you click through):

```bash
# (Pro) Visible Chrome window: you choose edition, language and Download; Fenpod only listens,
# captures the link, cancels the browser download and downloads the ISO itself.
fenpod image download win11-client-arm64 --interactive

# No automation at all: the page opens in your default browser (or open it on any machine),
# you right-click the Download button -> "Copy link address" and paste the link into the terminal.
fenpod image download win11-client-arm64 --manual

# Already have a link? Download it directly:
fenpod image download --url 'https://software.download.prss.microsoft.com/...iso?...' --dest packages/windows-vm/iso-drop/Win11_ARM64.iso
```

When the automated path is rejected and you are on a terminal, Fenpod prints this hint; it never opens a window on its own. Both flags also work on **`fenpod image download-recommended`**. Environment equivalents (these apply to every Microsoft ISO resolve, including **`fenpod image check-update`**):

| Variable | Effect |
|----------|--------|
| `FENPOD_MICROSOFT_DOWNLOAD_INTERACTIVE=1` | same as `--interactive` |
| `FENPOD_MICROSOFT_DOWNLOAD_MANUAL=1` | same as `--manual` (takes precedence) |
| `FENPOD_MICROSOFT_DOWNLOAD_INTERACTIVE_TIMEOUT_SEC` | how long `--interactive` waits for you (default 600) |

`--interactive` (Pro) needs a graphical session (on Linux, `DISPLAY` or `WAYLAND_DISPLAY`) and a Chrome/Chromium; over SSH or on a headless server use `--manual`. Pick the language the image expects (normally *English (United States)*): the pinned/published SHA-256 is per language, and `--interactive` ignores a link for another language or architecture and tells you in the terminal. Ctrl-C or closing the window aborts cleanly.

**Manual download** (required when URLs are placeholders or Microsoft requires a browser):

```bash
fenpod image guide --format full
```

The guide prints the **official Microsoft page**, catalog hints, and where to copy the file. Brief output:

```bash
fenpod image guide --format brief
```

### 4. Place the `.iso` where `create-vm` will find it

Pick **one** approach:

| Method | What to do |
|--------|------------|
| **iso-drop** (simplest) | Copy **exactly one** `*.iso` into `packages/windows-vm/iso-drop/` — **no rename required** if it is the only file. |
| **cache** (after `fenpod image download`) | Leave the file under `packages/windows-vm/cache/` with the manifest `filename`. |
| **Explicit path** | `export WINDOWS_ISO=/absolute/path/to/your.iso` before `create-vm` / `automate`. |
| **stage helper** | `fenpod image download /path/to/your.iso` |

See also [`iso-drop/README.txt`](https://github.com/fenpod/fenpod/blob/main/packages/windows-vm/iso-drop/README.txt).

### 5. Sanity-check before creating the VM

```bash
# Multi-edition Win10/11: pick Pro for unattended install (create-vm runs this too)
fenpod image resolve-index /path/to/your.iso

# Optional: compare size to manifest content_length_bytes when sha256 is not pinned
ls -lh packages/windows-vm/iso-drop/*.iso
```

Then continue with [onboarding Track C](https://fenpod.com/onboarding#track-c-sumex-tardoc-reference-vm) or **`fenpod automate --from-scratch`**.

---

## Manual download from Microsoft (by host platform)

> **Microsoft's terms apply.** Windows ISOs come straight from Microsoft's own download
> pages; Fenpod never hosts or redistributes Windows media. By downloading (in the browser or
> with `fenpod image download`) you accept Microsoft's terms for that download and for the
> Windows licence you install (evaluation, or your own licence/product key).

Use these when **`fenpod image download`** cannot fetch the file (placeholder URL, registration wall, or browser-only ARM64 picker).

### macOS Apple Silicon (`darwin:arm64`) — Windows 11 ARM64 + Pro

1. Open **[Download Windows 11](https://www.microsoft.com/software-download/windows11)** or **[Windows 11 ARM64](https://www.microsoft.com/software-download/windows11arm64)**.
2. Download the **ARM64** disk image — **never** the x64 ISO on Apple Silicon.
3. Filenames often include **`A64FRE`** or **`ARM64`**.
4. Set **`ISO_MANIFEST_ID=win11-client-arm64`**, place one `.iso` in **`iso-drop/`**, run **`fenpod image resolve-index`** to confirm **Pro** is selected.
5. QEMU guest type: **`Windows11_ARM64`** (default on arm64 hosts).

### macOS Intel (`darwin:amd64`)

**Sumex reference (default `fenpod image recommend`):**

1. **[Evaluate Windows Server 2022](https://www.microsoft.com/en-us/evalcenter/evaluate-windows-server-2022)** → **Download the ISO** → **64-bit** / your language.
2. Often **`SERVER_EVAL_x64FRE_en-us.iso`**. At install: **Server with Desktop Experience**.
3. **`ISO_MANIFEST_ID=ws2022-eval-x64`**.

**Developer desktop (Pro):**

1. Same **[Windows 11 download](https://www.microsoft.com/software-download/windows11)** page → **x64** ISO (not ARM64).
2. Multi-edition ISO → unattended install targets **Windows 11 Pro** via **`fenpod image resolve-index`**.
3. **`ISO_MANIFEST_ID=win11-client-x64`**, or **`fenpod project up --project projects/dev-minimal --from-scratch`**.

### Linux x86_64 (`linux:amd64`)

Same two paths as **macOS Intel**: **`ws2022-eval-x64`** (Sumex / Server eval) or **`win11-client-x64`** (Windows 11 **Pro** x64 for dev). QEMU on Linux amd64 runs **x64 guests only**.

### Linux aarch64 (`linux:arm64`)

Same as **macOS Apple Silicon**: **Windows 11 ARM64** only → **`win11-client-arm64`**, **Pro** via **`image resolve-index`**. Do not use Server x64 or x64 client ISOs.

### Other amd64 options

| Option | When to use |
|--------|-------------|
| **Windows 11 Development Environment (.ova zip)** | Pre-built dev desktop — manifest id **`example-wde-qemu-amd64`** |
| **Windows Server 2025 eval** | When published — manifest placeholder **`ws2025-eval-x64`** |

---

## Fenpod catalog (Windows aliases + developer packages)

The **Fenpod catalog** (`fenpod-catalog.json`) lists friendly names you can put in **declarative state** or resolve on the CLI:

| State / CLI | Example | Resolves to |
|-------------|---------|-------------|
| `windows.install.image` | `win11pro` | `win11-client-x64` or `win11-client-arm64` (by host CPU) |
| `install:` / `packages:` | `visual-studio-community:latest` | winget id + args from catalog |
| `install:` | `chocolatey:2.2.2` | Chocolatey bootstrap (version pin when defined) |
| `install:` | `bundle:dev-desktop` | Expands to multiple catalog entries |

**Published URL:** `https://fenpod.com/fenpod-catalog.json`  
**Signature:** `https://fenpod.com/fenpod-catalog.json.sig` (Ed25519, key `winbox-official-2026`) — verified on `fenpod update` when present.  
**Project overlays:** `catalog.merge: [./my-catalog.json]` in your state file, or APT-style **`fenpod catalog source add`** — see **[Fenpod catalog](https://fenpod.com/catalog)**.

```bash
fenpod update                          # refresh published catalog + image-manifest (cache)
fenpod upgrade                         # how to upgrade the fenpod binary (re-run ./install.sh / rebuild)
fenpod catalog list                    # all entries (text)
fenpod catalog list --format json      # scriptable index
fenpod catalog list --section windows  # aliases + edition notes
fenpod catalog fetch
fenpod catalog resolve --image win11pro
fenpod catalog resolve "visual-studio-community:latest" "dotnet-sdk-8:latest"
fenpod plan-state path/to/state.yaml   # includes catalog_resolution
fenpod apply-state path/to/state.yaml  # host: ISO download + exe staging
fenpod catalog download --from-state path/to/state.yaml
```

**`fenpod apply-state`** / **`fenpod project state apply`** run **host** convergence: ISO download + staged **exe/msi**. **Guest** installs (winget, staged exe/msi, **`guest_script`**) use **`fenpod project state apply --guest`** or **`fenpod project up --apply-guest`**. The optional Sumex/TARDOC example is a **project** ([`projects/sumex-tardoc-reference/`](https://github.com/fenpod/fenpod/tree/main/projects/sumex-tardoc-reference)), not a hardcoded `automate` path.

**Project catalog overlay** in `fenpod.toml`:

```toml
[catalog]
merge = "catalog/my-team.json"   # or merge = ["a.json", "b.json"]
```

Copy **`fenpod-catalog.example.json`** to **`fenpod-catalog.json`** beside the image manifest to customize entries locally.

---

## `image-manifest.json` fields (operators)

Each entry under **`images[]`** describes one downloadable artifact:

| Field | Role |
|-------|------|
| **`id`** | Passed to **`fenpod image download`** and **`ISO_MANIFEST_ID`**. |
| **`kind`** | `iso` or `iso` (zip needs **`unzip`** on the host). |
| **`url`** | Direct download when set; `REPLACE_…` means manual download + update manifest. |
| **`source_page`** | Official Microsoft page — shown by **`fenpod image guide`**. |
| **`filename`** | Basename under **`windows-vm/cache/`** after automated download. |
| **`verify_sha256` / `sha256`** | When `true`, download fails on mismatch; eval ISOs often ship with `verify_sha256: false` until you record a hash locally. |
| **`qemu.guest_arch`** | `amd64` vs `arm64` — must match host for QEMU. |
| **`qemu.supported_host_arch`** | Host CPUs allowed for this entry. |

Copy **`image-manifest.example.json`** to **`image-manifest.json`** and edit URLs/hashes for your environment. **`fenpod automate`** copies the example if the manifest is missing.

---

## CLI quick reference

| Command | Purpose |
|---------|---------|
| **`fenpod image recommend`** | Suggested **`ISO_MANIFEST_ID`** for this host (`--format json` or `text`). |
| **`fenpod image fetch-manifest`** | Pull published **`image-manifest.json`** (optional **`--write-local`**). |
| **`fenpod image download <id>`** | Download / verify per manifest; prints absolute ISO path. |
| **`fenpod image download-recommended`** | **`fenpod image recommend`** + **`fenpod image download`** in one step. |
| **`fenpod image guide`** | Human-readable download instructions (`--format brief` \| `full`). |
| **`fenpod image resolve-index <iso>`** | Pick **Pro** / Server Standard for multi-edition ISOs. |
| **`fenpod image download <path>`** | Copy ISO into the expected layout. |

Without `fenpod` on PATH (from a checkout):  
`./scripts/fenpod image guide --format full`

---

## Troubleshooting

| Symptom | Likely cause | What to do |
|---------|--------------|------------|
| `create-vm` exits on **x64** filename on Mac ARM | Wrong ISO architecture | Download **Win11 ARM64**; see [Choose the right image](#choose-the-right-image-first). |
| QEMU cannot start guest | ISO arch ≠ host | Run **`fenpod image recommend`** and match **`qemu.guest_arch`**. |
| `fenpod image download win11-client-*` fails with *Sentinel* / *bot protection* | Microsoft rejected the automated picker | Retry with **`--manual`** (paste the link from your own browser) or, with Pro, **`--interactive`** (visible browser, you click); see [step 3](#3-download-or-print-official-instructions). |
| `fenpod image download` fails URL / hash | Placeholder manifest | Use **`fenpod image guide --format full`**; download in browser; update manifest or use **`iso-drop/`**. |
| **Home** installed instead of **Pro** | Wrong image index on multi-edition ISO | Run **`fenpod image resolve-index`**; confirm **Pro** in output; or set **`WINDOWS_IMAGE_INDEX`**. |
| Wrong Windows edition installed | Multi-index ISO | Run **`fenpod image resolve-index`**; or set **`WINDOWS_IMAGE_INDEX`**. |
| Several ISOs in one folder | Ambiguous pick | Keep **one** file in **`iso-drop/`**, or set **`WINDOWS_ISO`**. |
| Guest type registration fails | Guest ostype mismatch | `qemu-system-* list ostypes \| rg -i windows`; set **`WINDOWS_OSTYPE`** per [windows-vm README](https://github.com/fenpod/fenpod/blob/main/packages/windows-vm/README.md). |

---

## After the ISO is ready

1. **`fenpod setup-host --install`** — host tools and manifest checks; **requires QEMU** on PATH for VM work (verifies `qemu-system-*`; does **not** install QEMU).
2. **`fenpod automate --from-scratch`** — full pipeline, or **`fenpod manual`** for step-by-step commands.
3. While the ISO downloads, use the checklist in [windows-vm README — While the Windows ISO downloads](https://github.com/fenpod/fenpod/blob/main/packages/windows-vm/README.md#while-the-windows-iso-downloads).
