---
title: Licenses
description: Fenpod Community, Fenpod Pro, and third-party licenses you will encounter.
outline: deep
editLink: https://github.com/fenpod/fenpod/edit/main/docs/licenses.md
---

# Licenses

## Fenpod software

| Product | License |
|---------|---------|
| **Fenpod Community** | [Apache License 2.0](https://github.com/fenpod/fenpod/blob/main/LICENSE) — see also [`NOTICE`](https://github.com/fenpod/fenpod/blob/main/NOTICE) |
| **Fenpod Pro** | Proprietary EULA (not Apache-2.0). The source is private; the binaries are published as releases of `fenpod/fenpod-pro-dist` |

How the editions differ technically: **[Editions](./editions.md)**. Pro details: [Fenpod website](https://fenpod.com).

Fenpod does **not** grant rights to Microsoft Windows, QEMU, Sumex validators, or other third-party components.

## Third-party components (their terms are yours to follow)

| Component | Why it appears | How Fenpod helps |
|-----------|----------------|------------------|
| **QEMU** | Required hypervisor for VMs | Free software (GPL-2.0), installed from Homebrew or your distribution: there is no licence to accept. `fenpod setup-host --install` installs it when missing |
| **Windows** | Guest OS ISO | You download evaluation/licensed ISOs per Microsoft terms — see [Windows ISO](./windows-iso.md) |
| **Sumex validators** | Optional Pro / example workload only | Never redistributed by Fenpod; obtain under your Sumex licence. Pro pack docs live in the private overlay after `sync-pro-overlay.sh pull` |

## Unattend template note

The bundled template `packages/windows-vm/templates/win_nt6_unattended.xml` is **Apache-2.0** (Copyright 2026 Inoyu), written from Microsoft's documented unattend schema. Override it with `FENPOD_UNATTEND_TEMPLATE` to use your own.
