---
title: Architecture
description: Risk register, ADRs, and pointers to package documentation.
editLink: https://github.com/fenpod/fenpod/edit/main/docs/architecture/README.md
---

# Architecture notes

## System map

```mermaid
flowchart TB
  subgraph host ["macOS / Linux host"]
    CLI["fenpod CLI"]
    QEMU["QEMU hypervisor"]
    ART["Artifact HTTP :18765"]
  end

  subgraph guest ["Windows guest VM"]
    AGENT["fenpod-agent :8080"]
    PS["PowerShell harness"]
  end

  subgraph data ["Declarative inputs"]
    TOML["fenpod.toml"]
    STATE["state/target.yaml"]
    CAT["Signed catalog"]
  end

  CLI --> TOML
  CLI --> STATE
  CLI --> CAT
  CLI --> QEMU
  CLI --> ART
  CLI -->|agent NAT :18080 to :8080| AGENT
  AGENT --> ART
  AGENT -.->|legacy until section 18.2| PS
```


## Documentation map

```mermaid
flowchart LR
  ARCH["architecture/README"]
  HOSTGO["host-python-to-go-migration"]
  AGENT["agent-ps-migration"]
  GEN["generic-projects"]
  ADR["adr/"]
  RISK["RISK_REGISTER"]
  E2E["e2e-local.md"]

  ARCH --> HOSTGO
  ARCH --> AGENT
  ARCH --> GEN
  ARCH --> ADR
  ARCH --> RISK
  HOSTGO --> E2E
  AGENT --> E2E
```

- **[External inspiration (UTM, Quickemu)](external-inspiration.md)** — QEMU/SPICE reference (UTM on Apple Silicon; Quickemu caveats).
- **[Host Python → Go migration](host-python-to-go-migration.md)** — **complete** (Python host removed 2026-11-17; see also [python-host-deprecation.md](python-host-deprecation.md)). Historical strangler plan (agent-only, hard-earned lessons, handoff-first Phase 2), test gates, Bubble Tea TUI, shared `fenpod-core`.
- **[Agent tasks vs PowerShell](agent-ps-migration.md)** — **WinRM decision complete** (agent-only); §18.2 scratch signed 2026-10-06; **§18.3 orchestration PS deleted** (specialize + recipes remain).
- **[Generic projects vs example workloads](generic-projects.md)** — `fenpod.toml`, `state/target.yaml`, `catalog.merge.json`, and `guest_script` (Sumex/TARDOC as an example project only).
- **[Remote managed Windows host (Pro)](remote-managed-host.md)** — enroll an existing Windows PC with secure pairing, one-shot agent install, and CLI targeting (draft).
- **[Risk register](RISK_REGISTER.md)** — known technical and process risks, with mitigations tracked in-repo.
- **[ADRs](adr/)** — architecture decisions (e.g. [0001 — Provisioning ISO ownership](adr/0001-provisioning-iso-ownership.md), [0002 — CLI UX and declarative state](adr/0002-cli-ux-declarative-state.md)).

For day-to-day setup, tests, and CLIs, start with [Getting started](https://fenpod.com/onboarding) and the [repository `README.md`](https://github.com/fenpod/fenpod/blob/main/README.md). Before any VM: [Windows installation ISO](https://fenpod.com/windows-iso). Product naming: [BRANDING.md](../BRANDING.md). Use cases and comparisons: [use-cases.md](../use-cases.md), [comparison.md](../comparison.md). **Python 3.12+** is required for all `packages/*` Python projects (`requires-python >= 3.12` in each `pyproject.toml`).

**Host install (macOS / Linux):** [Install guide](https://fenpod.com/install) and [`packaging/install.sh`](https://github.com/fenpod/fenpod/blob/main/packaging/install.sh) (Go binary: build from a checkout or GitHub Release download; curl one-liner). **QEMU 7.2+ is mandatory** for VM automation — `./install.sh` / **`fenpod setup-host --install`** installs qemu/xorriso/p7zip when missing; **`fenpod setup-host`** verifies `qemu-system-*`.
