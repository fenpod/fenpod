---
title: Releasing
description: Versioning, tags, and Go release binaries for the fenpod host CLI and guest agent.
editLink: https://github.com/fenpod/fenpod/edit/main/RELEASING.md
---

# Releasing (monorepo)

This repo ships a **Go host CLI** (`packages/fenpod`) and a **Go guest agent** (`packages/fenpod-agent`) for **Fenpod**. There are no Python distributions any more (the Python host `fenpod` and the PyPI packages were retired on 2026-11-17). Version bumps are coordinated manually when you cut a release. **Canonical forge is Gitea** (CI via Gitea Actions); GitHub is a public mirror (PRs welcome) — see [docs/DUAL_HOST.md](docs/DUAL_HOST.md). Public URL today: **`https://github.com/fenpod/fenpod`**. Naming: [docs/BRANDING.md](docs/BRANDING.md).

## Release artifacts

| Artifact | How |
|----------|-----|
| Local binary | `./scripts/build-fenpod.sh` → `bin/fenpod` (Pro-capable when the Pro overlay is synced; Community behaviour without a license) |
| Community release | `./scripts/release-edition.sh community` → `dist/fenpod-host/fenpod-<os>-<arch>` (darwin/linux × arm64/amd64) + `SHA256SUMS`, plus the guest agent build |
| Pro release (private) | `./scripts/sync-pro-overlay.sh pull && ./scripts/release-edition.sh pro` → `dist/fenpod-host/fenpod-pro-<os>-<arch>` + `install-pro.sh` + `README-PRO.txt` — **never attach to the public GitHub Release** |
| Host CLI only | `./scripts/release-fenpod-host.sh` → same `fenpod-<os>-<arch>` + `SHA256SUMS` (no guest agent) |
| Install from clone | `./install.sh` (→ `packaging/install.sh`; builds with Go from a checkout) or `--release` / `--from-dir dist/fenpod-host` → `~/.local/bin/fenpod` |
| Host tools + CLI | `./install.sh` (default) or `fenpod setup-host --install` |
| Homebrew | `brew install --HEAD ./packaging/homebrew/fenpod-go.rb` |

CI (`fenpod-host` job) cross-compiles and uploads `dist/fenpod-host/` as a workflow artifact. Attach the Community binaries **and `SHA256SUMS`** to the GitHub Release when cutting a tag: `packaging/install.sh` downloads `releases/latest/download/fenpod-<os>-<arch>` (or `FENPOD_RELEASE_TAG`) and verifies it against `SHA256SUMS`.

## Workload packs (Pro)

Community trees keep stub READMEs under `packages/sumex-ref-env` / `packages/tardoc-engine`. Full sources live in the private Pro overlay (`packages/fenpod/pro/workloads/packages/`); materialize with `./scripts/sync-pro-overlay.sh pull`. Their host helpers are Pro subcommands of the same binary (`fenpod sumex-staging write|verify`, `fenpod tardoc-validate`), so they ship inside `fenpod-pro-<os>-<arch>` — there is nothing separate to publish.

## Checklist

1. **Version:** bump `version` in `packages/fenpod/cmd/fenpod/main.go` (and `MinAgentVersion` in `packages/fenpod-core/protocol/protocol.go` if the agent protocol changed); update the matching **`CHANGELOG.md`** files.
2. **CI:** push a branch and confirm **`.github/workflows/ci.yml`** is green, or run the same jobs locally with **`./scripts/ci-local.sh --parallel`** (clean checkout of `HEAD`, CI's Go version; Windows/macOS runner jobs excluded).
3. **Offline checks:** `./scripts/run-tests.sh` (Go only); optionally `./scripts/e2e-qemu-local.sh` on a host with QEMU + ISO.
4. **Git tag:** e.g. **`v0.1.0`** on the commit you publish (monorepo tag).
5. **Build + publish:** pushing the `v*` tag runs **`.github/workflows/release.yml`**: host tests, then `FENPOD_VERSION=<tag> ./scripts/release-assets.sh` (4 host binaries with the tag injected as `main.version`, `fenpod-runtime-<version>.tar.gz` with guest assets + Windows agents, one `SHA256SUMS`), then `gh release create --generate-notes`. Dry-run locally with `FENPOD_VERSION=v0.1.0 ./scripts/release-assets.sh`. Licensing: Apache-2.0; full text in **`LICENSE`**, attribution in **`NOTICE`** (**Copyright 2026 Inoyu**).

After a **tagged tarball** exists on GitHub, you can add a stable **`url` + `sha256`** to **`packaging/homebrew/fenpod-go.rb`** so **`brew install ./packaging/homebrew/fenpod-go.rb`** works without **`--HEAD`**.

**Operator install docs:** **`packaging/README.md`** (canonical), repo-root **`install.sh`** (curl / clone entrypoint → **`packaging/install.sh`**; Go build or release binary), and the docs site **`/install`**. Public URL: **`https://fenpod.com/install`**.

**Do not publish Sumex validator binaries.** Release binaries contain only Fenpod code and bundled metadata (schemas, manifest JSON URLs, etc.). Sumex `.exe` files stay in gitignored **`bin/sumex-staging/`** on each developer machine.
