---
title: Install
description: Install the fenpod CLI (macOS & Linux) — a single Go binary, from a GitHub Release or built from a checkout.
outline: deep
editLink: https://github.com/fenpod/fenpod/edit/main/packaging/README.md
---

# Installing Fenpod (macOS & Linux)

Canonical source for this page; the [documentation site](https://fenpod.com/install) includes it via a VitePress rewrite. For VM work, read **[Getting started](https://fenpod.com/onboarding)** and **[Windows ISO](https://fenpod.com/windows-iso)** first.

## What this installer does

**`./install.sh`** (thin wrapper → **`packaging/install.sh`**) and the Homebrew flow below install:

- **`fenpod`** — a single, statically linked Go binary for QEMU-based Windows VM automation (no Python, pip, or pipx needed)
- Missing **QEMU** / **xorriso** / **p7zip** via **`fenpod setup-host --install`** (default; skip with **`--skip-host-tools`**)

They do **not** install a **Windows ISO** or create a VM.

| Host | Typical QEMU stack |
|------|-------------------|
| **macOS** | `./install.sh` (or `fenpod setup-host --install`) installs **qemu**, **xorriso**, **p7zip** via Homebrew when missing. **p7zip** is required so Windows ISO extract still works when **hdiutil** cannot attach (common on headless hosts). |
| **Linux** | Distro packages via **`fenpod setup-host --install`** (apt/dnf/pacman): **qemu-system-***, **xorriso**, **p7zip-full** (Debian/Ubuntu) or **p7zip** (Fedora/Arch), plus OVMF/firmware as needed. |

**Recommended VM host path:**

```bash
./install.sh               # CLI + qemu/xorriso/p7zip when missing
fenpod setup-host          # verify
fenpod doctor
```

Or, if the CLI is already installed: **`fenpod setup-host --install`**.

## Installer output

**`install.sh` / `packaging/install.sh`** uses colored, structured output when stdout is a TTY. It respects **[NO_COLOR](https://no-color.org/)** and falls back to plain ASCII in CI or pipes (`curl … | bash`).

| Variable | Effect |
|----------|--------|
| `NO_COLOR=1` | Disable ANSI colors |
| `FENPOD_INSTALL_FORCE_COLOR=1` | Force colors (e.g. in a log viewer) |

## Editions

| Edition | What you get | Install |
|---------|--------------|---------|
| **Community** (default) | Apache-2.0 CLI + QEMU VMs + generic catalog apply | `curl …/install.sh \| bash` or GitHub Release binary |
| **Pro** | Pro overlay build (`-tags fenpod_pro`); runs as Community without a licence | `install-pro.sh <binary> [--license <license.json>]` |

`fenpod version --format json` prints `"edition":"community"` or `"edition":"pro"` (Pro also reports `"pro_binary":true`). See [Editions](../docs/editions.md) and [licenses](../docs/licenses.md). Pro details: [Fenpod website](https://fenpod.com).

Maintainer builds: `./scripts/sync-pro-overlay.sh pull && ./scripts/release-edition.sh pro` → `dist/fenpod-host/` (includes `install-pro.sh`).

## How to distribute / install (macOS & Linux)

| Path | Best for | Command |
|------|----------|---------|
| **Root `install.sh`** | Clone, GitHub source zip/tarball, curl one-liner | `./install.sh` or `curl …/install.sh \| bash` (checkout + Go → build from source; otherwise the GitHub Release binary; Go build from a shallow clone as last resort) |
| **GitHub Release** | Newcomers without a Go toolchain or git | Published by `.github/workflows/release.yml` on a `v*` tag: `fenpod-<os>-<arch>` ×4 + `fenpod-runtime-<version>.tar.gz` + one `SHA256SUMS`; the installer fetches and verifies the binary and runtime (`--release`) |
| **Local release directory** | Air-gapped hosts, testing a release build | `./install.sh --from-dir dist/fenpod-host` |
| **Homebrew (macOS, Linux)** | Binary and guest files without keeping a clone | local tap, then `brew install --HEAD "$USER/local/fenpod-go"` (see [Homebrew](#homebrew-macos--linuxbrew)) |
| **`fenpod setup-host --install`** | CLI already installed | Installs missing qemu/xorriso/p7zip (brew / apt / dnf / pacman) |

Canonical logic stays in **`packaging/install.sh`**; root **`install.sh`** is the public entrypoint so source archives unpack with `./install.sh` at the top level.

## Quick start (recommended)

The host CLI is a **Go binary**. The installer picks its source automatically:

1. **Checkout + `go` on `PATH`** (Go 1.25+) → builds with **`./scripts/build-fenpod.sh`** (Pro-capable when the Pro overlay is synced; behaves as Community without a license).
2. **Otherwise** → downloads **`fenpod-<os>-<arch>`** and **`fenpod-runtime-<version>.tar.gz`** from GitHub Releases, verifies them against **`SHA256SUMS`**, and installs the runtime to `~/.fenpod/runtime/current`.
3. **No release asset** → shallow **git clone** + Go build (needs **git** and **go**).

Force a source with **`--go`** (build) or **`--release`** (prebuilt binary).

```bash
curl -fsSL https://raw.githubusercontent.com/fenpod/fenpod/main/install.sh | bash
```

**Pin a release tag** (after you publish tags):

```bash
FENPOD_RELEASE_TAG=v0.1.0 curl -fsSL https://raw.githubusercontent.com/fenpod/fenpod/main/install.sh | bash
```

**From a clone** (or GitHub source archive — `install.sh` is at the archive root):

```bash
./install.sh                                # CLI + qemu/xorriso/p7zip when missing
./install.sh --skip-host-tools              # CLI only (CI / offline)
./install.sh --go                           # require a Go build from source
./install.sh --release                      # prebuilt release binary, no Go needed
./install.sh --dry-run                      # show what would happen; writes nothing
./install.sh --bin-dir /opt/fenpod/bin      # install somewhere other than ~/.local/bin
```

Then:

```bash
fenpod --help
fenpod setup-host
```

**Release installs are self-contained.** `--release` (and the default remote install) downloads `fenpod-<os>-<arch>` **and** `fenpod-runtime-<version>.tar.gz` (guest templates, scripts, catalog, schemas and the Windows guest agent `.exe`s), verifies both against `SHA256SUMS`, and extracts the runtime to **`~/.fenpod/runtime/<version>`** with **`~/.fenpod/runtime/current`** pointing at it (`FENPOD_HOME` overrides `~/.fenpod`). No clone is needed.

How the binary finds its guest assets (the "harness root"), first match wins:

1. `FENPOD_HARNESS_ROOT` (developers: point it at a git checkout);
2. a checkout found by walking up from the current directory (`packages/windows-vm/image-manifest.json`);
3. a runtime installed next to the binary by a package manager (`<dir of the binary>/../share/fenpod/runtime`);
4. the installed runtime at `$FENPOD_HOME/runtime/current`.

**Upgrades keep what you downloaded.** Windows ISOs, the prepared install image and the
driver and package caches are stored in `$FENPOD_HOME/data` and linked into each runtime
version, so installing a new version does not download or rebuild them again. The first
upgrade from a version that kept them inside `runtime/<version>` moves them there (a file
whose name is already taken is kept in `$FENPOD_HOME/data/.previous-<version>`; delete that
folder once you no longer need it). To free space, empty `$FENPOD_HOME/data/*` rather than
deleting the `data` folder itself (fenpod recreates missing folders, but older versions do not).
Saved installs (`~/.fenpod/saved-installs`; `FENPOD_SAVED_INSTALL_DIR` overrides it) and VMs
(`~/.fenpod/qemu`) were never inside the runtime folder and are untouched. Neither follows
`FENPOD_HOME`: they stay under your home folder.

**Before VM automation:**

1. Host tools are installed by default with **`./install.sh`**. If you used **`--skip-host-tools`**, run **`fenpod setup-host --install`**.
2. Obtain the correct **Windows installation ISO** for your CPU — **[Windows ISO guide](https://fenpod.com/windows-iso)**.
3. Run **`fenpod setup-host`** to verify (use **`--skip-qemu-check`** only for offline/CI-style runs without a VM).

Quick ISO commands (from a repo clone):

```bash
fenpod image recommend
fenpod image guide --format full
fenpod image download-recommended   # when manifest URLs are configured
```

To pin a **commit** instead of `main`, use a `raw.githubusercontent.com/.../<sha>/install.sh` URL, or clone and run **`./install.sh`** locally.

### Environment variables

| Variable | Effect |
|----------|--------|
| `FENPOD_GO_BIN` | Install path of the binary (default `~/.local/bin/fenpod`; `--bin-dir DIR` sets `DIR/fenpod`) |
| `FENPOD_RELEASE_TAG` | Release tag to download (`latest` default) |
| `FENPOD_HOME` | Where the runtime is installed (`~/.fenpod` default → `runtime/<version>`, `runtime/current`) |
| `FENPOD_RELEASES_BASE_URL` | Releases base URL (default `https://github.com/fenpod/fenpod/releases`; for mirrors / local tests) |
| `FENPOD_INSTALL_BINARY=0` | Never download a release binary; build with Go instead |
| `FENPOD_GIT_REF` | Branch or tag for the remote git clone used by the Go-build fallback (`main` default) |
| `WITH_HOST_TOOLS=1` | Install qemu/xorriso/p7zip when missing (default; `WITH_HOST_TOOLS=0` = `--skip-host-tools`) |

### Options

| Flag | Meaning |
|------|--------|
| *(none)* | Go build from a checkout when `go` is on `PATH`; else the GitHub Release binary; else clone + Go build |
| `--go`, `--build` | Build from source with Go (clones the repo when not run from a checkout) |
| `--release` | Only install the prebuilt GitHub Release (binary + runtime bundle; no Go, no git) |
| `--from-dir DIR` | Install `DIR/fenpod-<os>-<arch>` (e.g. `dist/fenpod-host` from `./scripts/release-edition.sh community`); Pro binaries go through [`install-pro.sh`](./install-pro.sh) |
| `--bin-dir DIR` | Install into `DIR` instead of `~/.local/bin` |
| *(default)* | After CLI install, run **`fenpod setup-host --install`** (qemu/xorriso/p7zip when missing) |
| `--skip-host-tools` | CLI only — do not install qemu/xorriso/p7zip |
| `--with-host-tools` | No-op (host tools are already the default) |
| `--dry-run` | Print the plan without writing anything; the host-tools step only prints the package-manager command |

Re-running the installer replaces the binary in place (atomic rename).

**Not supported:** `--python`, `--pypi`, and `--venv-only` exit with an error. They belonged to a Python host that was removed on 2026-11-17, before the first public release; `fenpod` is a single Go binary and was never published to PyPI under this name.

---

## Homebrew (macOS / Linuxbrew)

Homebrew only installs formulae from a tap (a formula file given by path is refused), so put the formula in a local tap first:

```bash
cd /path/to/fenpod
brew tap-new "$USER/local"
cp packaging/homebrew/fenpod-go.rb "$(brew --repository "$USER/local")/Formula/"
brew install --HEAD "$USER/local/fenpod-go"
```

To update later, copy the formula again and run `brew upgrade --fetch-HEAD "$USER/local/fenpod-go"`.

The formula builds the Community binary with Go, installs the guest files it needs (templates, scripts, catalog and the Windows guest agent) next to it in `<prefix>/share/fenpod/runtime`, and pulls **qemu**, **xorriso**, and **p7zip** as dependencies. No clone is needed afterwards.

Downloads and caches (Windows ISOs, the prepared install image) are kept in `$(brew --prefix)/var/fenpod`, so `brew upgrade` does not download them again.

---

## Go host CLI from a checkout (developers)

```bash
./scripts/build-fenpod.sh                   # → bin/fenpod (Pro-capable when the Pro overlay is synced)
./scripts/fenpod version                    # auto-builds bin/fenpod when missing
./scripts/release-edition.sh community      # → dist/fenpod-host/fenpod-<os>-<arch> + SHA256SUMS
./scripts/release-edition.sh pro            # → dist/fenpod-host/fenpod-pro-<os>-<arch> (private overlay)
./scripts/release-fenpod-host.sh            # Community cross-compile only (same artifact names)
FENPOD_VERSION=v0.1.0 ./scripts/release-assets.sh   # all public release assets -> dist/release/
```

Live e2e: `./scripts/e2e-qemu-local.sh`. When Microsoft's bot protection rejects the direct ISO download, `fenpod image download <id> --manual` opens your default browser and asks for the link to be pasted. **Fenpod Pro** adds a browser fallback that drives a locally installed **Chrome/Chromium** (chromedp; `FENPOD_CHROME_PATH` overrides, **`fenpod image install-browser`** reports which browser it found) and `--interactive`, a visible Chrome window where you complete the picker and Fenpod captures the link.

---

## QEMU on Linux

Install **`qemu-system-x86_64`** or **`qemu-system-aarch64`** from your distribution, or let **`fenpod setup-host --install`** do it (apt/dnf/pacman). **git** is only needed for clone-based installs; **go** (1.25+) only for building from source.

---

## Troubleshooting

| Symptom | What to try |
|---------|-------------|
| `fenpod: command not found` | Add **`~/.local/bin`** (or your `--bin-dir`) to **`PATH`**. |
| Another `fenpod` is first on `PATH` | Run **`command -v fenpod`** and remove or reorder the other entry, then check with **`fenpod version --format json`** (`"implementation":"go"`). |
| No release binary for your platform / tag | Install **Go 1.25+** and re-run (`--go`), or set **`FENPOD_RELEASE_TAG`**. |
| `Checksum mismatch` | Re-download; if it persists, the release asset and `SHA256SUMS` disagree — report it. |
| Remote install needs `git` | Only for the Go-build fallback — use **`--release`**, or clone and run **`./install.sh`**. |
| `could not locate harness root` | Run from a checkout or **`export FENPOD_HARNESS_ROOT=/path/to/fenpod`**. |
| QEMU / p7zip missing | **`fenpod setup-host --install`** or re-run **`./install.sh`**, then **`fenpod setup-host`**. |
| `HTTP Error 404` for catalog / image-manifest URLs | Check **https://fenpod.com/** is reachable; local **`packages/windows-vm/*.json`** and **`.cache/fenpod/`** still work offline. |
