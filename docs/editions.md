---
title: Editions
description: What Fenpod Community includes, how a Pro build differs, and how licence files and the Community fallback work.
outline: deep
editLink: https://github.com/fenpod/fenpod/edit/main/docs/editions.md
---

# Editions

Fenpod ships as one `fenpod` command in two builds.

| | **Community** | **Pro** |
|--|---------------|---------|
| Source | This repository (Apache-2.0) | Community + a private overlay built with `-tags fenpod_pro` (proprietary EULA) |
| `fenpod version` | `"edition":"community"` | `"edition":"pro"` while a licence is active; `"community"` otherwise |
| Without a licence | — | Behaves exactly like Community |

Pro details, pricing and downloads: **[Fenpod website](https://fenpod.com)**.

## What Community includes

Everything needed for a disposable Windows guest on macOS or Linux, unattended from ISO to ready guest:

- QEMU VM lifecycle (`create-vm`, `start-vm`, `stop-vm`, `destroy-vm`, `quickstart`, `project up`)
- Windows ISO resolve and direct download from Microsoft, or a local ISO; unattended install, agent bootstrap
- Signed [catalog](./catalog.md) (signatures are verified), declarative `state/target.yaml`, plan/apply
- Generic exe / msi / winget / `guest_script` installs with `::progress` reporting
- Guest agent and its web UI (jobs, logs, live progress); the guest tray is opt-in and shows a status icon
- Host checks, guest diagnostics, raw VM screen capture (`vm-screenshot`), agent gate checklist

## Community and Pro side by side

| Area | Community | Pro |
|------|-----------|-----|
| Windows install handoff | Normal handoff; a basic fallback relaunches QEMU from disk when the install medium keeps booting and the guest is unreachable | Full boot-loop recovery: screen-aware veto, soft eject when the guest is idle, frozen-guest unstick |
| Windows ISO | Direct Microsoft picker download, `--manual` (paste the link from your browser), local ISO | Adds the browser fallback when Microsoft's bot protection refuses the direct download (headless or `--interactive`), `image install-browser`, `image research-releases` |
| Guest tray | Status icon: state in the tooltip, menu to open the status page and logs | Popup card with progress bar, task stepper, warnings, log tail, success animation |
| Provisioning check | Warns when SetupComplete did not finish and continues | Fails closed |
| Diagnostics | `vm-screenshot`, `guest-boot-diag`, guest logs | `diagnose` bundle, `install-phase` screen classification and template tools, `vm-input` |
| Catalog | Signature verification | Maintainer signing and publishing (`catalog sign`, `catalog refresh-publish`), `image analyze-iso-drop` |
| Packages | Generic installers | Host package cache, toolchain recipes, domain workloads, remote managed hosts |

Commands marked **(Pro)** in `fenpod help` are provided by the Pro overlay. In a Community build they print a one-line pointer to the website and exit non-zero; nothing else changes.

## Licence files (technical)

A Pro build enables its features only when `license.Evaluate()` reports a valid licence at process start.

| Item | Value |
|------|-------|
| Path | `$FENPOD_PRO_LICENSE`, else `$XDG_CONFIG_HOME/fenpod/license.json`, else `~/.config/fenpod/license.json` |
| Format | JSON: `version` (1), `edition` (`"pro"`), `not_after` (RFC 3339), optional `not_before`, `customer`, `kind`, `extra` |
| Install | `fenpod license activate <file>` (validates, writes the path above atomically with mode 0600) |
| Inspect | `fenpod license status` (JSON: edition, `pro_binary`, licence status and message) |
| Development | `FENPOD_PRO_DEV=1` enables Pro in an overlay development build without a licence; a release build may ignore it |

| Licence status | Behaviour |
|----------------|-----------|
| `valid` | Pro extensions register; `edition` is `pro` |
| `missing` / `invalid` / `expired` | The same binary runs as Community: create-vm, catalog and generic apply keep working |

An expired licence is never a hard stop. Renewing means installing a new licence and starting a new `fenpod` process.

Community accepts any well-formed file (it has no Pro features to unlock). A Pro build registers a `license.Hook` whose `Verify` decides which documents it accepts (for example signed licences only); a file it refuses reports status `invalid` with the reason.

Extensions may contribute other licence kinds through `license.RegisterHook` and extra `fenpod license` sub-commands through `ext.RegisterLicenseCLI`; a Pro build lists them in `fenpod license` usage.

## Switching a machine to Pro

Replace the `fenpod` binary on `PATH` with a Pro build (`packaging/install-pro.sh <binary> [--license <file>]`). Projects, catalogs and guests stay as they are.

## Licences of third-party components

Fenpod does **not** grant rights to Microsoft Windows, QEMU, Sumex validators, or other third-party components. See [Licenses](./licenses.md).
