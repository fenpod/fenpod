---
title: Branding & naming
description: Fenpod product name, CLI, packages, and environment variables.
editLink: https://github.com/fenpod/fenpod/edit/main/docs/BRANDING.md
---

# Fenpod — branding & naming

This document is the **single source of truth** for how we name the product, CLI, packages, and repository in prose, code, and docs. When in doubt, follow this guide.

## Tagline

**Windows testing, the UNIX way.**

Editions: **Fenpod Community** (open source) and **Fenpod Pro**. Website: <https://fenpod.com>.

## Product identity

| Role | Name | Example |
|------|------|---------|
| **Product** (marketing, README titles, website) | **Fenpod** | “Fenpod automates QEMU Windows guests.” |
| **CLI command** | **`fenpod`** | `fenpod setup-host` |
| **Go module / binary** (host CLI) | **`packages/fenpod`** → **`fenpod`** | `./scripts/build-fenpod.sh`, release asset `fenpod-<os>-<arch>` |
| **Project config file** | **`fenpod.toml`** | at workspace root |
| **Environment variables** | **`FENPOD_*`** (short prefix only) | `FENPOD_PROJECT_DIR` |
| **GitHub repository** (URL slug) | **`fenpod`** | `github.com/fenpod/fenpod` |
| **Docs site** | published separately | <https://fenpod.com> |

**Do not** use the former name **WinBox** (retired 2026-12), **“Windows VM harness”**, or the legacy slug **`windows-vm-harness`** as the **product name** in user-facing text. Prefer **Fenpod**; use the GitHub URL only where a clone link is needed.

### Spelling: Fenpod vs fenpod

| Context | Form | Example |
|---------|------|---------|
| Product name (prose, titles) | **Fenpod** | Capital **F** only |
| CLI, files, env vars, release assets | lowercase **`fenpod`** | `fenpod`, `fenpod.toml`, `FENPOD_PROJECT_DIR` |

## Monorepo layout (technical names)

| Package / area | Directory | CLI | Purpose |
|----------------|-----------|-----|---------|
| Host CLI (Go) | `packages/fenpod` | **`fenpod`** | QEMU, automation, catalog/state, `fenpod.toml` projects |
| Guest agent (Go) | `packages/fenpod-agent` | `fenpod-agent.exe` (guest) | Structured tasks on NAT `:18080` |
| Shared Go module | `packages/fenpod-core` | _(library)_ | Catalog, protocol, license, progress |
| Guest assets | `packages/windows-vm` | _(data)_ | ISO drop, cache, image manifest, catalog, guest scripts, probes |
| Example workload: Sumex helpers (Pro) | `packages/sumex-ref-env` (stub README here; the package is in the Pro overlay) | **`fenpod sumex-staging write\|verify`** (Pro) | Download/install **scripts** and staging manifest — **never ships Sumex `.exe`** |
| Example workload: TARDOC spec & checks (Pro) | `packages/tardoc-engine` (stub README here; the package is in the Pro overlay) | **`fenpod tardoc-validate`** (Pro) | Official spec, offline + live checks and parity vs Sumex REST (when you run validators locally) |

The former Python package tree `packages/fenpod-orchestrator/` was removed on 2026-11-17; prefer **Fenpod** / **`fenpod`** in user-facing text.

## Voice & tone (docs)

**Messaging and positioning:** maintained with the website, not in this repository.

- Prefer **Fenpod** + **`fenpod`** over the repo slug as product name.
- Lead with **`fenpod`** (from a checkout: **`./scripts/fenpod`**).
- **QEMU is mandatory for VM automation** (7.2+). `./install.sh` and **`fenpod setup-host --install`** install it when missing; **`fenpod setup-host`** verifies `qemu-system-*`.
- Domain names (**TARDOC**, **Sumex**, **TARMED**) describe **optional example workloads**, not the product name.

## Distribution (releases)

Nothing is published to PyPI: the Python host and the `sumex-ref-env` / `tardoc-engine` Python distributions were removed before the first public release.

| Artifact | What is published | What is **not** published |
|----------|-------------------|---------------------------|
| **`fenpod-<os>-<arch>` (GitHub Release, Community)** | **`fenpod`** Go binary with bundled schema/signing metadata, the runtime bundle `fenpod-runtime-<version>.tar.gz` (guest assets and guest agent), `SHA256SUMS` | QEMU, Windows ISO, Sumex validator `.exe` |
| **`fenpod-pro-<os>-<arch>` (releases of `fenpod/fenpod-pro-dist`)** | Pro-capable binary incl. Sumex/TARDOC helpers (`fenpod sumex-staging`, `fenpod tardoc-validate`) | Any Sumex installer binaries, tariff DB files |
| **Git / GitHub Releases** | Source, docs; the catalog JSON is served from <https://fenpod.com> | `bin/sumex-staging/*.exe`, `bin/*_silent_install/` (gitignored) |

Sumex/TARDOC is an **example workload of Fenpod Pro**, driven via the Fenpod projects `projects/sumex-tardoc-reference` and `projects/tardoc-engine`. Those projects and their supporting packages (`packages/sumex-ref-env`, `packages/tardoc-engine`) live in the private Pro overlay; this repository only has stub READMEs for them — **not** standalone products.

## CLI presentation

- **Help header:** `fenpod help` — Fenpod, disposable local Windows VMs on macOS/Linux (QEMU).
- **Session header** (colour TTY): **Fenpod** · **`fenpod`**
- **Version:** `fenpod version --format json` (`name`, `version`, `edition`, `pro_binary`, `implementation: go`)

## HTTP User-Agent strings

Use the **`fenpod-`** prefix for host-owned HTTP clients (a User-Agent token, not a package name):

- Pro host mirror: `fenpod-host-mirror/1.0` (`packages/fenpod/pro/hostmirror`).
- Sumex download (Pro pack): `fenpod-sumex-tools/1.0` (`validators.manifest.json`).

## Paths & placeholders in documentation

| Avoid (product voice) | Prefer |
|----------------------|--------|
| “clone fenpod” (slug as product name) | “clone the **Fenpod** repository” or `git clone …/fenpod.git` |
| `cd /path/to/fenpod` (fixed path in docs) | `cd /path/to/<your-checkout>` |
| “the fenpod monorepo” (slug as product name) | “the **Fenpod** monorepo” (GitHub: `fenpod/fenpod`) |

## Defaults

| Setting | Default | Env override |
|---------|---------|--------------|
| Artifact HTTP tree | `harness` / `workspace` on port `18765` | host artifact server (`FENPOD_ARTIFACT_HTTP`, `FENPOD_ARTIFACT_HTTP_PORT`) |
| Provisioning marker | `.fenpod-provisioning` | `FENPOD_PROVISIONING_MARKER` (directory: `FENPOD_PROVISIONING_DIR`, default `fenpod`) |
| NAT rule | `fenpod-nat` | `FENPOD_NAT_RULE_NAME` |
| Extra REST forward (used by the Sumex example workload) | `34228` | `FENPOD_VALIDATOR_HOST_PORT`, `FENPOD_VALIDATOR_GUEST_PORT` |
| Host cache | `.cache/fenpod/` | guest-control log path: `FENPOD_GUEST_LOG` |

Port forwards also accept **`HOST_PORT`** / **`GUEST_PORT`** / **`NAT_RULE_NAME`** when set outside Fenpod.

### Environment variable prefix

Use the **`FENPOD_`** prefix only — keep names short. **Do not** introduce `FENPOD_HARNESS_`, `FENPOD_MANAGER_`, or other elongated prefixes. Code reads overrides through `packages/fenpod/internal/env` (`FENPOD_<SUFFIX>`). Legacy longer prefixes are not supported.

## Visual identity

Single source of truth for marks, palette, and typography. Used by the website ([`fenpod-site/.vitepress/`](https://github.com/fenpod/fenpod-site/tree/main/.vitepress)), CLI colour accents, and any future marketing artwork.

### Marks

| Asset | File | Use |
|-------|------|-----|
| **Icon** (colour: pod of three panes) | [`fenpod-icon.svg`](https://fenpod.com/fenpod-icon.svg) | Favicon, nav, hero, social cards |
| **Icon** (monochrome, `currentColor`) | [`fenpod-icon-mono.svg`](https://fenpod.com/fenpod-icon-mono.svg) | Single-colour contexts (terminals, prints, watermarks) |
| **Logo lockup** (icon + wordmark) | [`fenpod-logo.svg`](https://fenpod.com/fenpod-logo.svg) | Marketing pages, READMEs at full width |

**Construction:** on a 64×64 viewBox, a capsule (58×34, fully rounded, 3 px gradient stroke Pod blue → Pod violet) holds three rounded panes (12×16, 3.5 px radius): blue, violet and a lit cyan pane, the fresh guest you get on every rebuild. Never draw it as a 2×2 grid of squares (too close to the Microsoft logo). Dark-background lockup: [`fenpod-logo-dark.svg`](https://fenpod.com/fenpod-logo-dark.svg); full guide: [fenpod.com/brand](https://fenpod.com/brand).

**Wordmark:** `Fenpod` set in **Inter 700**, letter-spacing −0.5. Uses `currentColor` so the same SVG works on light and dark backgrounds.

**Clear space:** keep at least **8 px** (icon-only) or **16 px** (logo lockup) of empty space on every side.

**Don’t:** recolour the gradient, rotate the mark, redraw the panes as another shape, or render the wordmark in a font other than Inter.

### Colour palette

| Token | Hex | Use |
|-------|-----|-----|
| `--wb-blue` | **#2563EB** | Primary brand; CTAs, links, active states |
| `--wb-blue-soft` | **#3B82F6** | Hover / lighter brand surfaces |
| `--wb-purple` | **#7C3AED** | Gradient end; accents |
| `--wb-cyan` | **#06B6D4** | Info, “Fully scriptable” accent |
| `--wb-green` | **#10B981** | Success, “Cross platform” accent |
| `--wb-yellow` | **#F59E0B** | Warning, “Fast setup” accent |
| `--wb-red` | **#EF4444** | Errors, destructive actions |
| `--vp-c-text-1` light | **#0F172A** | Primary text on light surfaces |
| `--vp-c-text-2` light | **#475569** | Secondary text on light surfaces |
| `--vp-c-bg` dark | **#08101E** | Dark site background (radial gradient base) |
| `--vp-c-text-1` dark | **#F1F5F9** | Primary text on dark surfaces |
| `--vp-c-text-2` dark | **#94A3B8** | Secondary text on dark surfaces |

**Primary gradient:** `linear-gradient(135deg, #2563EB 0%, #7C3AED 100%)` — used on the hero headline, primary buttons, and the icon front face.

**Light theme background:** `linear-gradient(180deg, #F8FAFC 0%, #EEF2FF 100%)`.
**Dark theme background:** `radial-gradient(ellipse at 50% -10%, #0E1A36 0%, #08101E 55%, #050A16 100%)`.

Both themes share the **same semantic palette** (blue/purple/cyan/green/yellow/red). Only surfaces and text colour differ. Tokens are wired in [`.vitepress/theme/custom.css`](https://github.com/fenpod/fenpod-site/blob/main/.vitepress/theme/custom.css) of the `fenpod-site` repository.

### Typography

| Family | Use | Source |
|--------|-----|--------|
| **Inter** | UI / body / headings | [Google Fonts](https://fonts.google.com/specimen/Inter) — weights 400, 500, 600, 700 |
| **JetBrains Mono** | Code, terminals, `fenpod.toml` snippets | [Google Fonts](https://fonts.google.com/specimen/JetBrains+Mono) — weights 400, 500, 600 |

**Type scale:**

| Role | Size | Weight | Letter spacing | Line height |
|------|------|--------|----------------|-------------|
| H1 | **56 px** (clamp 36–56) | 700 | −1.5% | 110% |
| H2 | **36 px** (clamp 28–44) | 600 | −0.5% | 110% |
| H3 | **24 px** | 600 | 0% | 130% |
| Body large | **16 px** | 400 | 0% | 150% |
| Body | **14 px** | 400 | 0% | 150% |
| Small | **12 px** | 400 | 0% | 150% |
| Code | matches body | 400 / 500 | 0% | 150% |

OpenType: enable `cv11, ss01, ss03` (single-storey *a*, alternate *l*) — set globally in `custom.css`.

### Iconography in features

Feature card icons use [**Lucide**](https://lucide.dev) line icons (MIT licensed, 24×24 grid, 2 px stroke). Each icon is rendered at 28 px on a 48 px badge with the palette colour at 14 % opacity behind it.

| Feature | Lucide icon | Stroke colour | File (in `fenpod-site`) |
|---------|-------------|---------------|------|
| Fast setup | `zap` | `#F59E0B` | [`.vitepress/theme/icons/zap.svg`](https://github.com/fenpod/fenpod-site/blob/main/.vitepress/theme/icons/zap.svg) |
| No licensing headaches | `scale` | `#7C3AED` | [`.vitepress/theme/icons/scale.svg`](https://github.com/fenpod/fenpod-site/blob/main/.vitepress/theme/icons/scale.svg) |
| Cross platform | `monitor` | `#10B981` | [`.vitepress/theme/icons/monitor.svg`](https://github.com/fenpod/fenpod-site/blob/main/.vitepress/theme/icons/monitor.svg) |
| Fully scriptable | `terminal` | `#06B6D4` | [`.vitepress/theme/icons/terminal.svg`](https://github.com/fenpod/fenpod-site/blob/main/.vitepress/theme/icons/terminal.svg) |
| Disposable environments | `trash-2` | `#EF4444` | [`.vitepress/theme/icons/trash-2.svg`](https://github.com/fenpod/fenpod-site/blob/main/.vitepress/theme/icons/trash-2.svg) |
| Local by design | `shield` | `#2563EB` | [`.vitepress/theme/icons/shield.svg`](https://github.com/fenpod/fenpod-site/blob/main/.vitepress/theme/icons/shield.svg) |

**Adding new icons:** copy the SVG body from [lucide.dev](https://lucide.dev), save under `public/icons/` in the `fenpod-site` repository, set `stroke` to the matching palette token, and reference it from `index.md` as `icon: { src: /icons/<name>.svg, width: 28, height: 28 }`. Update the `nth-child()` background colour in `custom.css` to match.

### Light vs dark themes

| Token | Light | Dark |
|-------|-------|------|
| Background | `#F8FAFC → #EEF2FF` (linear) | `#0E1A36 → #050A16` (radial) |
| Surface (cards) | `#FFFFFF → #F8FAFC` | `rgba(22, 34, 60, 0.78) → rgba(13, 22, 42, 0.78)` |
| Border | `rgba(15, 23, 42, 0.08)` | `rgba(96, 130, 196, 0.18)` |
| Text primary | `#0F172A` | `#F1F5F9` |
| Text secondary | `#475569` | `#94A3B8` |
| Brand | `#2563EB` | `#3B82F6` |
| Hero name | gradient `#2563EB → #7C3AED` | gradient `#60A5FA → #A78BFA` |

VitePress defaults to **dark** (`appearance: 'dark'` in `config.mts`); the moon/sun toggle switches to light.

## Website (VitePress)

- **Site title:** Fenpod
- **Published URL:** [fenpod.com](https://fenpod.com) — **user guides** (built from the public [`fenpod/fenpod-site`](https://github.com/fenpod/fenpod-site) repository; this file and `RELEASING.md` are not published there).
- **Getting started:** […/onboarding](https://fenpod.com/onboarding) (source: `docs/onboarding.md`)
- **Use cases, comparison, Pro:** maintained in the `fenpod-site` repository
- **Windows ISO:** […/windows-iso](https://fenpod.com/windows-iso) (source: `docs/windows-iso.md`)
- **Install:** […/install](https://fenpod.com/install) (source: `packaging/README.md`)
- **Build:** the [`fenpod-site`](https://github.com/fenpod/fenpod-site) repository runs **`npm run sync-docs`** (copies the canonical docs from this repository) then VitePress — edit the sources here, not the generated copies in `fenpod-site`.
- **Repository link:** GitHub **`fenpod/fenpod`**

## Packaging & install

- Scripts under **`packaging/`**; public entry: repo-root **`install.sh`** → **`packaging/install.sh`**
- Install docs: **“Installing Fenpod (macOS & Linux)”**

## Copyright & attribution

**Copyright 2026 Inoyu** — see root **`LICENSE`** and **`NOTICE`**.

## GitHub repository

Repositories and their roles: **[GITHUB_REPOSITORY.md](https://github.com/fenpod/fenpod/blob/main/docs/GITHUB_REPOSITORY.md)**.

## Checklist for new contributions

- [ ] User-facing prose says **Fenpod** (capital F) for the product and **`fenpod`** for the command, never the repository slug as the product name.
- [ ] New env vars use **`FENPOD_`** only (never `FENPOD_HARNESS_` / `FENPOD_MANAGER_`).
- [ ] New projects use **`fenpod.toml`**.
- [ ] HTTP clients use a **`fenpod-…`** User-Agent token where applicable.
- [ ] Package READMEs link to this file for naming questions.
