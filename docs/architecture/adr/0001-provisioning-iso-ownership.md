---
title: 'ADR 0001 — Provisioning ISO ownership'
editLink: https://github.com/fenpod/fenpod/edit/main/docs/architecture/adr/0001-provisioning-iso-ownership.md
---

# ADR 0001 — Provisioning ISO (`tardoc-provisioning.iso`) ownership

> **Historical (2026-04).** Written for the removed Python host (`fenpod-orchestrator`). Today the provisioning ISO is `fenpod-provisioning.iso`, built by the Go host (`fenpod build-provisioning-iso`, `packages/fenpod/internal/provision`); it carries the guest agent and first-boot scripts only. The Sumex-specific files named below are not in this repository: that workload is a Fenpod Pro pack and installs through catalog steps, not through the ISO. The decision that still stands: the ISO builder is generic and owned by the host CLI.

- **Status:** Accepted (monorepo: orchestrator + sumex-ref-env)
- **Date:** 2026-04-05
- **Context:** The secondary ISO built by **`fenpod build-provisioning-iso`** packs **SYSTEM-time** guest files: **`provision-sumex-prerequisites.ps1`** and helpers from **`sumex-ref-env`** (`packages/sumex-ref-env/`), optional **`AccessDatabaseEngine.exe`** from **`packages/fenpod-orchestrator/windows-vm/`**, optional **`bin/sumex-staging/*.exe`**, and **`Install-SumexValidators.ps1`**. Orchestration code lives in **`fenpod-orchestrator`** (`build_provisioning_iso.py`).

## Decision

- **Builder implementation** stays in **`fenpod-orchestrator`** (generic “materialize staging dir → hybrid ISO” using **hdiutil** / **xorriso** / **mkisofs**).
- **Sumex-specific file selection** remains declared in code paths that read **`sumex_ref_env_dir()`** and repo **`bin/sumex-staging/`** — i.e. **sumex-ref-env-owned content**, **orchestrator-owned automation**.

## Consequences

- If **`fenpod-orchestrator`** and **`sumex-ref-env`** are ever published as separate installable packages, **`sumex-ref-env`** must either depend on a published orchestrator version that exposes a stable **“build provisioning ISO”** API, or document that operators invoke **`fenpod build-provisioning-iso`** with the same inputs.
- No third-party installer bytes are committed; ACE drop remains optional local file.

## Alternatives considered

- **Move builder entirely to `sumex-ref-env`** — rejected for early layout: would duplicate ISO tooling or force **`tardoc-engine`** / **`sumex-ref-env`** users to install Sumex tooling for unrelated orchestrator demos.
- **Opaque blob pack in B** — deferred until a dedicated pack registry exists in the orchestrator.
