---
title: Fenpod catalog
description: Public package catalog, APT-style sources, Ed25519 signatures, and verified downloads.
outline: deep
editLink: https://github.com/fenpod/fenpod/edit/main/docs/catalog.md
---

# Fenpod catalog

The catalog keeps Windows setup **reproducible and verifiable** — part of Fenpod’s disposable, scriptable workflow.

Fenpod ships a **public catalog** (`fenpod-catalog.json`) with Windows image aliases, host-staged installers (exe/msi/zip), winget/choco packages, and bundles. For **testing Windows apps from macOS or Linux**, start with **`bundle:windows-app-testing`** (WinGet, WebView2, VC++ redists, Git, .NET 8, Chrome). The optional Sumex example uses **`bundle:vc-ace-prerequisites`** (alias `sumex-prerequisites`) — **Sumex validator binaries are never in the catalog**. The catalog is published on the Fenpod website and updated without a new CLI release.

**URLs:**

- Catalog: `https://fenpod.com/fenpod-catalog.json`
- Signature: `https://fenpod.com/fenpod-catalog.json.sig`
- Image manifest: `https://fenpod.com/image-manifest.json`

---

## Quick commands

```bash
fenpod quickstart                # interactive wizard (recommended first run; uses windows-app-testing)
fenpod doctor
fenpod update                    # refresh catalog sources + image-manifest
fenpod catalog list
fenpod catalog search app testing
fenpod catalog show bundle:windows-app-testing
fenpod image list
fenpod image search arm64        # Apple Silicon → win11-client-arm64
fenpod catalog source list
fenpod trust key list
```

---

## Examples at a glance

The signed catalog (`fenpod-catalog.json`) is JSON with four main areas:

| Section | Purpose |
|---------|---------|
| `windows_images` | ISO aliases (`win11pro`, `ws2022-eval`) → `image-manifest.json` ids per host CPU |
| `packages` | Installable specs (`id:version`, e.g. `git:latest`) |
| `bundles` | Ordered lists of package specs (e.g. `bundle:windows-app-testing`) |
| `host_tools` | Prerequisites on the Mac/Linux host (e.g. `qemu`) |

**Image manifest** (separate file, same site) lists download URLs and QEMU hints per ISO id (`win11-client-arm64`, `win11-client-x64`, …).

### Bundles (public catalog)

| Bundle | Typical use |
|--------|-------------|
| `windows-app-testing` | **Default for cross-host app testing** — WinGet, WebView2, VC++, Git, .NET 8 desktop + SDK, Chrome, 7-Zip, Notepad++ |
| `windows-guest-prereqs` | Minimal fresh-guest baseline (WinGet + WebView2 + VC++ + 7-Zip) |
| `dev-minimal-cli` | WinGet + Git + PowerShell 7 + Windows Terminal + .NET 8 SDK |
| `dev-polyglot` | .NET, Node, Python, Go, Rust, VS Code, Chocolatey |
| `dotnet-ci-headless` | CI builds without full Visual Studio IDE |
| `qa-web-automation` | Chrome, Node, Playwright |
| `vc-ace-prerequisites` | VC++ x86/x64 + 32-bit ACE (alias `sumex-prerequisites`) |
| `installer-build-toolchain` | Inno Setup, WiX, VS Build Tools, Windows SDK |
| `cloud-dev-cli` | AWS, Azure, `kubectl`, Terraform, Helm |
| `reverse-engineering` | HxD, ImHex, x64dbg, dnSpyEx, Cutter, Sysinternals Suite (hex + disassembly) |
| `hex-editors` | HxD + ImHex only (lightweight) |

```bash
fenpod catalog show bundle:windows-app-testing
fenpod catalog show git:latest
fenpod catalog search webview
fenpod image show win11-client-arm64
```

### Package providers (snippets)

Provider reference (not merged at runtime): [`examples/catalog/providers.reference.json`](https://github.com/fenpod/fenpod/blob/main/examples/catalog/providers.reference.json).

**WinGet (guest)** — resolved and installed inside the VM:

```json
"git": {
  "display_name": "Git for Windows",
  "provider": "winget",
  "versions": {
    "latest": {
      "winget_id": "Git.Git",
      "winget_args": [
        "--accept-package-agreements",
        "--accept-source-agreements"
      ]
    }
  },
  "default_version": "latest"
}
```

**EXE (host-staged, guest silent install)** — host downloads with SHA-256; guest runs `silent_args`:

```json
"vc-redist-x64": {
  "display_name": "Microsoft VC++ 2015-2022 x64",
  "provider": "exe",
  "versions": {
    "latest": {
      "url": "https://aka.ms/vs/17/release/vc_redist.x64.exe",
      "filename": "vc_redist.x64.exe",
      "sha256": "cc0ff0eb1dc3f5188ae6300faef32bf5beeba4bdd6e8e445a9184072096b713b",
      "silent_args": ["/install", "/quiet", "/norestart"]
    }
  },
  "default_version": "latest"
}
```

**Windows image alias** — picks ISO from manifest by host architecture:

```json
"win11pro": {
  "description": "Windows 11 Pro (unattended selects Pro on multi-edition ISO)",
  "tags": ["win11", "desktop", "client", "pro"],
  "by_host_arch": {
    "amd64": { "image_manifest_id": "win11-client-x64" },
    "arm64": { "image_manifest_id": "win11-client-arm64" }
  }
}
```

**Host tool** — how `fenpod host install` finds and installs a prerequisite on this host:

```json
"qemu": {
  "display_name": "QEMU",
  "target": "host",
  "detect": { "command": "qemu-system-aarch64", "version_flag": "--version" },
  "by_host_platform": {
    "darwin:arm64": { "provider": "brew", "formula": "qemu" },
    "linux:amd64": { "provider": "documented", "install_url": "https://www.qemu.org/download/" }
  }
}
```

### Already installed? (`installed_when`)

Each provider asks its package manager whether a package is installed and skips it when it is. Some software is on the computer without the package manager knowing: Windows 11 ships the WebView2 runtime hidden from the installed-programs list, so winget reports it missing and installs it again (over a minute). A version can say how to recognise it:

```json
"versions": {
  "latest": {
    "winget_id": "Microsoft.EdgeWebView2Runtime",
    "installed_when": {
      "registry_value": {
        "key": "HKLM\\SOFTWARE\\WOW6432Node\\Microsoft\\EdgeUpdate\\Clients\\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}",
        "name": "pv",
        "not_in": ["", "0.0.0.0"]
      }
    }
  }
}
```

| Condition | Holds when |
|---|---|
| `registry_value` (`key`, `name`, optional `not_in`) | the value exists and is not one of `not_in` (default: not empty). Keys start with `HKLM`, `HKCU` or `HKCR`. String values are compared as they are; `REG_DWORD` and `REG_QWORD` values as their decimal number (`"0"`, `"1"`). |
| `file` | the file exists; `%ProgramFiles%` and other `%NAME%` parts come from the guest's environment, and `*` stands for any part of a name, such as the version in a Store package's folder (`%ProgramFiles%\\WindowsApps\\Microsoft.WindowsTerminal_*_*__8wekyb3d8bbwe\\wt.exe`). |

Conditions are checked by the agent service, which runs as SYSTEM. `HKCU` and per-user variables such as `%LOCALAPPDATA%`, `%APPDATA%` and `%USERPROFILE%` therefore point to the SYSTEM account, not to the user signed in at the desktop: use `HKLM` keys and machine-wide paths, or a condition written for a per-user install never holds and the package is installed again on every apply.

Every condition given must hold. The step is then logged as `already installed (...) - skip`, before the provider is started; a `post_script` still runs. A package without `installed_when` behaves as before.

### Workspace state (`state/target.yaml`)

**Cross-platform Windows app testing** (public catalog only):

```yaml
# examples/state/windows-app-testing.yaml
windows:
  install:
    source: iso
    image: win11pro
    unattended: true
install:
  - bundle:windows-app-testing
  - powershell-7:latest
  - windows-terminal:latest
```

**Generic team dev VM** — same bundle, as a project:

```yaml
# projects/dev-minimal/state/target.yaml
install:
  - bundle:windows-app-testing
  - powershell-7:latest
  - windows-terminal:latest
```

**Example workload with project overlay** — public `dependencies:` first, then project bundle. This is the Sumex/TARDOC example, a **Fenpod Pro** pack (the project directory is a stub README in the Community repository):

```yaml
# projects/sumex-tardoc-reference/state/target.yaml (Fenpod Pro pack)
dependencies:
  - vc-redist-x86:latest
  - vc-redist-x64:latest
  - ace-32:latest
install:
  - bundle:sumex-tardoc-workload   # from catalog.merge.json (guest_script + guest_url_catalog)
```

Full files: [`windows-app-testing.yaml`](https://github.com/fenpod/fenpod/blob/main/examples/state/windows-app-testing.yaml), [`dev-minimal`](https://github.com/fenpod/fenpod/tree/main/projects/dev-minimal).

### Project catalog overlay (`catalog.merge.json`)

Teams add packages and bundles beside the public catalog (merged by priority). Example from the Sumex reference project (Fenpod Pro pack):

```json
{
  "packages": {
    "sumex-download-validators": {
      "provider": "guest_url_catalog",
      "target": "guest",
      "versions": {
        "latest": {
          "manifest": "manifest/guest-downloads.url-catalog.json",
          "script_root": "workspace",
          "staging_dir": "C:\\ProgramData\\fenpod\\sumex-staging"
        }
      }
    },
    "tardoc-start-validator": {
      "provider": "guest_script",
      "target": "guest",
      "versions": {
        "latest": {
          "script": "scripts/start-validator.ps1",
          "script_root": "workspace",
          "argv": ["-Install"]
        }
      }
    }
  },
  "bundles": {
    "sumex-tardoc-workload": {
      "install": [
        "sumex-download-validators:latest",
        "sumex-install-validators:latest",
        "tardoc-start-validator:latest",
        "tardoc-run-validator:latest"
      ]
    }
  }
}
```

#### Hints for your own packages

A merge file may carry a `hints` section that tells the apply step things a catalog
entry does not say. All keys are optional; hints of the projects you depend on apply too.

```json
{
  "packages": { "...": {} },
  "hints": {
    "always_run": ["my-deploy", "my-smoke-test"],
    "overlap_safe_with_visual_studio": ["my-git"],
    "visual_studio_packages": ["my-visual-studio"],
    "live_log_tails": {"my-deploy": ["C:\\ProgramData\\fenpod\\logs\\my-deploy.log"]},
    "diagnostic_logs": ["my-deploy.log"],
    "repo_zip_hints": {"my-repo.zip": "run scripts/package-repo.sh first"}
  }
}
```

| Key | Effect |
|---|---|
| `always_run` | These packages run on every apply, even when an earlier run finished them (deploys, smoke tests). |
| `overlap_safe_with_visual_studio` | These may install while Visual Studio is installing. |
| `visual_studio_packages` | Package ids of yours that install Visual Studio; packages listed in `overlap_safe_with_visual_studio` may run beside them. The hint does not change the time limit: set `timeout_seconds` on the package for a long install. |
| `live_log_tails` | Guest log files to show while the named package runs. |
| `diagnostic_logs` | Extra log file names (in the Fenpod log folder of the guest) for `fenpod guest-logs --all`. |
| `repo_zip_hints` | What to tell the user when a repository archive the plan needs is missing on the host. |

### Guest URL catalog (in-guest downloads)

For licensed or dynamic URLs, declare a manifest validated against `guest-url-catalog-v1.schema.json`:

```json
{
  "version": 1,
  "items": [
    {
      "id": "tardoc",
      "discover": {
        "overview_url": "https://www.sumex1.net/en/validators/tardoc/index.html"
      },
      "installer": "exe",
      "install_only": true
    }
  ]
}
```

Validate and apply:

```bash
fenpod catalog validate-url-manifest projects/my-app/manifest/guest-downloads.url-catalog.json
fenpod project state plan projects/my-app/state/target.yaml
fenpod project up --project projects/my-app --apply-guest
```

### Example-only catalog (`fenpod-catalog.example.json`)

Copy or merge for local experiments — includes template packages (`git-choco`, `example-zip-tool`, `dev-choco-stack`) not shipped in the signed public catalog:

```bash
cp packages/windows-vm/fenpod-catalog.example.json ./catalog/local.json
fenpod catalog source add local ./catalog/local.json --project --priority 50
```

---

## Declarative workspace state

Describe the VM stack in **`state/target.yaml`** (pointed to by `fenpod.toml`).

- **`dependencies:`** — catalog specs applied **first** (e.g. `vc-redist-x86:latest`, `ace-32:latest`, or `bundle:vc-ace-prerequisites` from the public catalog).
- **`install:`** — workload specs (winget, project `guest_script`, **`guest_url_catalog`**, project-local bundles).

**`guest_url_catalog`** (project catalog overlay): declarative JSON manifest of URLs to download inside the guest, with optional `silent_args` for unattended exe/msi/zip install. Validate a manifest before apply:

```bash
fenpod catalog validate-url-manifest projects/my-app/manifest/guest-downloads.url-catalog.json
```

Schema: `packages/fenpod/share/schema/guest-url-catalog-v1.schema.json`. A complete manifest ships with the Sumex example of Fenpod Pro (`projects/sumex-tardoc-reference/manifest/guest-downloads.url-catalog.json` in the Pro pack; not in the Community repository).

```bash
fenpod project state init
fenpod project state add win11pro
fenpod project state add bundle:vc-ace-prerequisites  # VC++ x86/x64 runtimes + 32-bit ACE
fenpod project state show
fenpod project state plan      # JSON plan + catalog resolution
fenpod project state apply     # host: ISO + staged exe/msi
fenpod project state apply --guest   # winget/choco in running VM
fenpod project up              # state apply + full VM pipeline (when state file exists)
fenpod project up --apply-guest      # include guest catalog installs after host apply
```

### Host platform (OS + CPU)

Catalog entries can target the **host** (macOS/Linux running Fenpod) using the same keys as `iso-recommendations.json`:

| Map | Example key | Use |
|-----|-------------|-----|
| `by_host_platform` | `darwin:arm64`, `linux:amd64` | Most specific (preferred) |
| `by_host_os` | `darwin`, `linux` | OS-wide default |
| `by_host_arch` | `amd64`, `arm64` | CPU-only (legacy `windows_images`) |

Resolution picks the most specific match. Plans include `host_platform` (`host_os`, `host_arch`, `profile_key`).

**Host tools** (`host_tools` in the catalog, `target: host`) describe prerequisites such as QEMU:

```yaml
# state/target.yaml
host:
  tools:
    - qemu
```

```bash
fenpod project state plan   # shows host_tools + install recipe for this machine
fenpod host status qemu         # installed? which version?
fenpod host install qemu        # install (brew on macOS) → qemu-system-* detect
fenpod host legal show qemu     # licence notes of a host tool, when its catalog entry has any
```

### License acceptance (EULAs)

A host tool entry may carry a `legal` block: a summary, an `acceptance` mode and `documents` (id, title, URL) — never the full licence text. **The public catalog needs none today:** its only host tool is QEMU, which is free software (GPL-2.0) installed from Homebrew or your distribution, so `fenpod host install qemu` asks for nothing. The mechanism exists for team catalogs that add tools with a EULA.

| `acceptance` | Behavior |
|--------------|----------|
| `informational` (default) | Shown by `fenpod host legal show <tool>`; nothing to accept |
| `required_before_install` | `fenpod host install <tool>` stops until every listed document is accepted |
| `installer_ui` / `delegated` | Not enforced by Fenpod (the licence step is left to the tool's own installer or package manager) |

Accept on the command line (there is no interactive prompt): `fenpod host install <tool> --accept-license <document-id>` (repeat per document), `--yes` to accept all listed documents, or `FENPOD_ACCEPT_LICENSES=<id>[,<id>…]`. `fenpod host legal accept <tool>` records it without installing. Acceptances are stored in `~/.config/fenpod/acceptances.json`, keyed by tool, document id and catalog digest.

Install providers for host tools: `brew` (formula), `brew_cask`, and `documented` (prints the install URL; you install it yourself, then check with `fenpod host status <tool>`).

Guest installs use **fenpod-agent** guest exec (short paths under `C:\ProgramData\fenpod\scripts\`):

| Provider | Mechanism |
|----------|-----------|
| **winget / choco / scoop** | Guest package managers via `Apply-CatalogPackage.ps1` / catalog plan (bootstrap packages first) |
| **exe / msi / zip** | Host stages to `.cache/fenpod/catalog-staging`, `copyto` guest, then silent install |
| **portable_zip** | Host-staged `.zip` extracted to `install_dir` (no setup.exe); optional `shim_name` in `C:\ProgramData\fenpod\bin` |
| **guest_script** | Project or harness `.ps1` declared in catalog (`script`, `script_root`, optional `copy` + `argv`) — see [generic projects](architecture/generic-projects.md) |

Package entries may declare **`requires`**: a list of other catalog specs (e.g. `scoop:latest`, `openjdk-21:latest`) installed automatically before the package. Scoop packages may set **`scoop_buckets`** (e.g. `extras`) so Fenpod runs `scoop bucket add` before `scoop install`. Example: **`ghidra:latest`** (Scoop extras + OpenJDK).

The VM must be running and logged in (`VM_USER` / `VM_PASSWORD`). Large winget packages (e.g. Visual Studio) may need `FENPOD_GUEST_INSTALL_TIMEOUT_MS` (default 2h).

See **[Examples at a glance](#examples-at-a-glance)** for bundle tables, JSON snippets, and full `state/target.yaml` samples.

---

## APT-style catalog sources

Add team or corporate catalogs alongside the official one:

| Registry | Path |
|----------|------|
| User | `~/.config/fenpod/catalogs/sources.json` |
| Project | `<workspace>/catalog/sources.json` |
| TOML | `[[catalog.sources]]` in `fenpod.toml` |

Higher **priority** wins when package or image ids overlap.

```bash
fenpod catalog source add team ./catalog/team-overlay.json --project --priority 50
fenpod catalog source add corp https://intranet.example/fenpod-catalog.json \
  --require-signature --trusted-key-id corp-it-2026
fenpod catalog source refresh
```

---

## Signatures and trust

Official catalogs are signed with **Ed25519**. The CLI verifies the `.sig` sidecar (or inline `signatures` in JSON) against trusted public keys:

- Bundled: `share/trusted-keys/default.json` (`winbox-official-2026`)
- User: `~/.config/fenpod/trusted-keys.json`

```bash
fenpod trust key add corp-it-2026 '<base64-public-key>'
```

What is checked, and when:

| File | Rule |
|---|---|
| Fenpod's published catalog and image manifest (`fenpod.com`) | Must be signed by a trusted key. If the signature is missing or does not match, the file is not used and nothing on disk changes; Fenpod carries on with the catalog that came with your version and says so. |
| A catalog from another address or source (`FENPOD_CATALOG_URL`, `catalog source add`) | A signature that is there must verify. An unsigned file is accepted and reported as not signed, unless the source has `require_signature` or strict mode is on. |

`fenpod update` writes a file only after these checks passed. To check a file yourself:

```bash
fenpod trust verify fenpod-catalog.json     # uses fenpod-catalog.json.sig beside it
```

The answer has `"signed": true` and the key id when a signature matched. `"signed": false` means there was no signature and nothing was verified; add `--require-signature` to make that an error.

Strict mode (reject every unsigned catalog):

```bash
export FENPOD_REQUIRE_SIGNED_CATALOG=1
```

**Maintainers:** `fenpod catalog refresh-publish` and `fenpod catalog sign` ship with the maintainer (Pro) build; Community verifies signatures only. See `packages/fenpod/share/signing/README.md`. The signing private key never lives in a checkout: it is read from `~/.config/fenpod/signing/` (or `$FENPOD_CONFIG_DIR/signing/`) or from `FENPOD_CATALOG_SIGNING_KEY_B64`; the old in-repo location still works with a warning.

---

## Download integrity

Host downloads (ISO, catalog exe/msi) use:

- **Resumable** `curl` (`-C -`, `.partial` files)
- **SHA-256** when listed in the catalog or image manifest
- **Size check** via `content_length_bytes` where provided

Package entries in the public catalog include `sha256` for Microsoft redistributables staged on the host.

---

## Environment variables

| Variable | Effect |
|----------|--------|
| `FENPOD_CATALOG_URL` | Override official catalog URL |
| `FENPOD_SKIP_REMOTE_CATALOG` | Skip remote catalog fetch |
| `FENPOD_REQUIRE_SIGNED_CATALOG` | Require valid signature |
| `FENPOD_IMAGE_MANIFEST_URL` | Override image manifest URL |

## Guest agent tasks

Catalog apply uses structured fenpod-agent tasks by default (`fenpod.catalog-plan`, `fenpod.catalog-package`, …). There is no PowerShell fallback any more (`FENPOD_AGENT_TASKS_FALLBACK` is ignored). See [agent ↔ PS migration policy](https://github.com/fenpod/fenpod/blob/main/docs/architecture/agent-ps-migration.md).

