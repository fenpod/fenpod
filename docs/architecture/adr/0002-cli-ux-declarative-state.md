---
title: 'ADR 0002 — CLI UX and declarative state construction'
editLink: https://github.com/fenpod/fenpod/edit/main/docs/architecture/adr/0002-cli-ux-declarative-state.md
---

# ADR 0002 — CLI UX and declarative state construction

- **Status:** Accepted (incremental delivery)
- **Date:** 2026-05-18
- **Context:** Fenpod accumulated many flat subcommands (`list-catalog`, `fetch-catalog`, `fenpod image download`, `plan-state`, …). New users struggle with discoverability, the split between **`fenpod.toml`** and YAML **state** files, and the lack of a guided path from “I want Win11 Pro + VS” to a persisted project definition.

## Goals

1. **Onboarding-first CLI** — progressive disclosure, sensible defaults, one-screen “what do I do next?”
2. **Tooling parity** — every human command has `--format json` (or dedicated JSON stdout) for scripts and CI
3. **Declarative state in the workspace** — `state/target.yaml` is the catalog-driven desired stack; **`fenpod.toml`** points at it and holds harness/workspace/deploy wiring
4. **Incremental construction** — `fenpod project state add win11pro`, `fenpod project state add visual-studio-community:latest` update state and are recorded in the project tree

## Non-goals (this ADR)

- Replacing **`deploy.steps`** overnight — `project up` keeps working; state file is the preferred source of truth for install lists
- Removing **`fenpod automate --profile …`** immediately — profiles remain for legacy one-shot runs; **projects** + **`guest_script`** are the target model (see [generic projects](../generic-projects.md))

## Decision

### Command taxonomy (target shape)

```text
fenpod
  doctor              # onboarding health + “what to run next”
  update              # refresh published fenpod-catalog + image-manifest
  upgrade             # upgrade the fenpod binary (re-run installer / rebuild)
  quickstart          # (phase 4) interactive wizard
  manual | setup-host

  catalog
    list | show | fetch | resolve | download

  image
    recommend | download | download-recommended | guide | resolve-index

  project
    init | validate | up
    state
      init | show | add | remove | set-image | plan | apply

  state               # (optional) global validate/plan when path passed

  vm …                # (phase 3) group create-vm, destroy-vm, tune-vm, …
```

**Phase 1 (done):** `catalog` group, `project state *`, `doctor`, `[state].file` in **`fenpod.toml`**.

**Phase 2 (done):** `image` group; legacy flat image/catalog command names removed.

**Phase 3 (done):** `project up` reads `state/target.yaml` when present — host apply, `ISO_MANIFEST_ID`, profile inference; merges with `deploy.steps` for guest recipes. Guest catalog apply includes **winget**, staged **exe/msi**, and project **`guest_script`** entries via `[catalog].merge`.

**Phase 4 (done):** `fenpod quickstart` interactive wizard (project + state + optional `project up`).

### Project layout

```text
my-workspace/
  fenpod.toml           # harness, shares, deploy, [state].file
  state/
    target.yaml         # schema_version 1.0 — windows.install.image, install: []
  catalog/
    sources.json        # optional APT-style source registry (project scope)
    team-overlay.json   # optional merge overlay
```

```toml
# fenpod.toml
[state]
file = "state/target.yaml"

[[catalog.sources]]
name = "team-tools"
path = "catalog/team-overlay.json"
priority = 50
```

### External catalog sources (APT-style)

Multiple named catalogs merge by **priority** (higher wins on duplicate ids). Registries: user `~/.config/fenpod/catalogs/sources.json`, project `catalog/sources.json`, and `[[catalog.sources]]` in `fenpod.toml`. Default **`fenpod-official`** uses the published GitHub Pages catalog. CLI: `fenpod catalog source list|add|remove|enable|disable|refresh`; `fenpod update` refreshes all enabled sources.

### Catalog signatures and download integrity

- **Ed25519** signatures over the catalog’s canonical JSON digest (`manifest_sha256` in a `.sig` sidecar or inline `signatures` array).
- Trusted public keys: bundled `share/trusted-keys/default.json` + user `~/.config/fenpod/trusted-keys.json` (`fenpod trust key list|add|remove`).
- Per-source policy: `require_signature`, `signature_url`, `trusted_key_ids`; global strict mode: `FENPOD_REQUIRE_SIGNED_CATALOG=1`.
- **Downloads** (ISO, catalog exe/msi): shared resumable `curl -C -` helper, optional `sha256` + `content_length_bytes`, partial files kept in `.partial` for resume.

### Name resolution (`fenpod project state add`)

| User input | Resolution |
|------------|--------------|
| `win11pro`, `win-11-pro` | Catalog `windows_images` alias → sets `windows.install.image` |
| `ws2022-eval` | Same |
| `visual-studio:latest` | Catalog package spec → appends to `install:` |
| `bundle:dev-desktop` | Expands in plan; stored as single bundle line in `install:` |

Normalization: lowercase, collapse `-` / spaces to match catalog keys (same rules as `catalog.resolve`).

### Human vs machine output

| Audience | Pattern |
|----------|---------|
| Human | Rich/plain text default; `*` marks recommended row for this host in `catalog list` |
| Scripts | `--format json` on list/show/plan/add/doctor |

## Consequences

- Onboarding docs (Track C/D) should center on: `project init` → `state init` → `add` → `plan` → `apply` (host) → `project up`
- Published **`fenpod-catalog.json`** remains the default catalog; project overlays via **`[catalog].merge`** and **`state.catalog.merge`**
- Tests: CLI help smoke, state file round-trip, add/remove integration

## Alternatives considered

- **Only JSON state, no YAML** — rejected; YAML matches Sumex state files and is easier to hand-edit
- **Put desired stack only in fenpod.toml** — rejected; TOML poor fit for nested `install:` lists and phases
- **Single `fenpod configure` TUI** — deferred to `quickstart` phase; requires more deps and maintenance
