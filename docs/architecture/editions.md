---
title: Community vs Pro editions
description: Extension architecture for Fenpod Community (Apache-2.0) and Fenpod Pro.
editLink: https://github.com/fenpod/fenpod/edit/main/docs/architecture/editions.md
---

# Fenpod editions

| | **Community** | **Pro** |
|--|---------------|---------|
| License | Apache-2.0 | Proprietary EULA |
| Binary | `fenpod` | `fenpod` built with `-tags fenpod_pro` |
| `fenpod version` | `"edition":"community"`, `"pro_binary":false` | `"edition":"pro"` when licensed; `"pro_binary":true` always |
| Source | This public GitHub repository (`fenpod/fenpod`) | Private overlay under `packages/fenpod/pro/` + `packages/fenpod-agent/pro/` (gitignored) |

## Runtime license (customer upgrade path)

End users do **not** sync the overlay. They install a Pro binary (published as releases of `fenpod/fenpod-pro-dist`) over Community with [`packaging/install-pro.sh`](../../packaging/install-pro.sh) (places Pro `fenpod` on `PATH` and runs `fenpod license activate`).

- Pro `register` calls `edition.MarkProBinary()` always, then `license.Evaluate()`.
- Missing / invalid / **expired** license → no Pro registrations; runtime `edition` stays `community` (Community verbs keep working).
- Valid license or `FENPOD_PRO_DEV=1` → `edition.Set(Pro)` and Pro registries load.
- Renewing is another `license activate` + new process.

Product journey copy: [docs/editions.md](../editions.md).

## Extension model

Community ships **empty registries** in [`packages/fenpod/internal/ext`](https://github.com/fenpod/fenpod/tree/main/packages/fenpod/internal/ext) and [`packages/fenpod-core/edition`](https://github.com/fenpod/fenpod/tree/main/packages/fenpod-core/edition). Pro is **not** `#ifdef`’d into Community sources: a private overlay registers implementations at link time via:

```go
//go:build fenpod_pro
import _ "github.com/fenpod/fenpod/packages/fenpod/pro/register"
```

Build:

```bash
./scripts/release-edition.sh community
./scripts/release-edition.sh pro   # needs packages/fenpod/pro from the private repo
```

## What lives only in Pro

Each item plugs in through a vendor-neutral hook; Community keeps a working default.

| Pro feature | Hook | Community default |
|-------------|------|-------------------|
| Host network cache (`hostmirror`, `/mirror/`, `fenpod cache …`) | `ext.RegisterHostCLI`, `ext.RegisterArtifactRoutes` | none |
| Toolchain recipes (Visual Studio, git/node/dotnet/nuget-cli, …) | agent `recipes.Register` | generic installers |
| Install-stall (boot-loop) recovery: visual veto, quiescence soft eject, frozen-guest unstick, throttled screen re-classification | `qemu.RegisterInstallStallRecovery` | `qemu.BasicStallRecovery`: disk-only relaunch once the disk has been stable past the force cap and the guest is unreachable |
| Browser-driven Microsoft picker (chromedp headless + `--interactive` capture), `image install-browser`, `image research-releases` | `imagedl.RegisterBrowserSupport`, `ext.RegisterHostCLI("image …")` | direct picker API, `--manual` paste, local ISO |
| Rich guest tray (popup card, progress, celebration) | agent `tray.RegisterRunner` (Pro agent starts the tray by default) | status icon (tooltip + menu), opt-in with `FENPOD_AGENT_TRAY=1` |
| Fail-closed SetupComplete policy | `ext.RegisterProvisioningPolicy` | warn-and-continue |
| `diagnose` bundle, `install-phase` CLI (classify, capture-reference, suggest, record), `vm-input` | `ext.RegisterHostCLI` | "requires Fenpod Pro" |
| Catalog signing/publishing (`catalog sign`, `catalog refresh-publish`), `image analyze-iso-drop` | `ext.RegisterHostCLI` (maintainer tools, registered without a licence) | verification only |
| Domain workloads (e.g. Swiss tariff validators: Sumex / TARDOC) | workload packs under `packages/fenpod/pro/workloads/` | stub READMEs only (bodies gitignored) |
| Remote managed hosts (`fenpod remote …`) | `ext.RegisterHostCLI` | QEMU-local only; see [remote-managed-host.md](./remote-managed-host.md) |

Still in Community because unattended installs depend on them: the screen phase classifier used by wait-guest (`internal/qemu/phase` + `share/install-phase-templates`), guest quiescence heuristics, the install-handoff policy package (`internal/qemu/handoff`) and durable package skip on resume.

Tracked pointers: [`packages/fenpod/PRO_OVERLAY.md`](https://github.com/fenpod/fenpod/blob/main/packages/fenpod/PRO_OVERLAY.md), [`packages/fenpod-agent/PRO_OVERLAY.md`](https://github.com/fenpod/fenpod/blob/main/packages/fenpod-agent/PRO_OVERLAY.md). Sync helper: [`scripts/sync-pro-overlay.sh`](https://github.com/fenpod/fenpod/blob/main/scripts/sync-pro-overlay.sh) (`pull` materializes packs into `projects/` so `harness.root = "../.."` keeps working).

## Community credibility line

Community must still: create-vm, provisioning ISO + agent SetupComplete bootstrap, artifact `/harness` share, generic winget/exe/msi/`guest_script` apply.

## Remote managed hosts (Pro)

Enrolling an **existing** Windows install (physical/cloud) is specified in [remote-managed-host.md](./remote-managed-host.md).

**Landed (Phase 1 scaffold):** Pro CLI `fenpod remote init|package|list|status|doctor|revoke|complete-claim`, controller CA, PowerShell enroll pack under `~/.config/fenpod/remote/`.

**Still open:** mTLS/WS channel, `--target remote:<id>`, artifact proxy, signed enroll EXE, live revoke.

Community remains QEMU-local only (no `remote` verb).
