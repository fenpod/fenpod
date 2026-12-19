---
title: Releasing
description: Versioning, tags, and Go release binaries for the fenpod host CLI and guest agent.
editLink: https://github.com/fenpod/fenpod/edit/main/RELEASING.md
---

# Releasing (monorepo)

This repo ships a **Go host CLI** (`packages/fenpod`) and a **Go guest agent** (`packages/fenpod-agent`) for **Fenpod**. There are no Python distributions: the earlier Python host was removed on 2026-11-17, before the first public release. Version bumps are coordinated manually when you cut a release. The canonical repository is **`https://github.com/fenpod/fenpod`** (CI: `.github/workflows/ci.yml`; releases: `.github/workflows/release.yml`); there is no other forge or mirror. Repositories: [docs/GITHUB_REPOSITORY.md](docs/GITHUB_REPOSITORY.md). Naming: [docs/BRANDING.md](docs/BRANDING.md).

## Release artifacts

| Artifact | How |
|----------|-----|
| Local binary | `./scripts/build-fenpod.sh` → `bin/fenpod` (Pro-capable when the Pro overlay is synced; Community behaviour without a license) |
| Community release | `./scripts/release-edition.sh community` → `dist/fenpod-host/fenpod-<os>-<arch>` (darwin/linux × arm64/amd64) + `SHA256SUMS`, plus the guest agent build |
| Pro release (built from the private `fenpod/fenpod-pro` overlay) | `./scripts/sync-pro-overlay.sh pull && ./scripts/release-edition.sh pro` → `dist/fenpod-host/fenpod-pro-<os>-<arch>` + `install-pro.sh` + `README-PRO.txt`. Pro binaries are published as releases of **`fenpod/fenpod-pro-dist`** — **never attach them to a release of this repository** |
| Host CLI only | `./scripts/release-fenpod-host.sh` → same `fenpod-<os>-<arch>` + `SHA256SUMS` (no guest agent) |
| Install from clone | `./install.sh` (→ `packaging/install.sh`; builds with Go from a checkout) or `--release` / `--from-dir dist/fenpod-host` → `~/.local/bin/fenpod` |
| Host tools + CLI | `./install.sh` (default) or `fenpod setup-host --install` |
| Homebrew | local tap: `brew tap-new "$USER/local"; cp packaging/homebrew/fenpod-go.rb "$(brew --repository "$USER/local")/Formula/"; brew install --HEAD "$USER/local/fenpod-go"` (see `packaging/README.md`) |

CI (`fenpod-host` job) cross-compiles and uploads `dist/fenpod-host/` as a workflow artifact. Nothing is attached by hand: pushing a `v*` tag runs `.github/workflows/release.yml`, which builds the Community assets and creates the GitHub Release (see the checklist). `packaging/install.sh` downloads `releases/latest/download/fenpod-<os>-<arch>` and `fenpod-runtime-<version>.tar.gz` (or the tag in `FENPOD_RELEASE_TAG`) and verifies both against `SHA256SUMS`.

## Workload packs (Pro)

Community trees keep stub READMEs under `packages/sumex-ref-env` / `packages/tardoc-engine`. Full sources live in the private Pro overlay (`packages/fenpod/pro/workloads/packages/`); materialize with `./scripts/sync-pro-overlay.sh pull`. Their host helpers are Pro subcommands of the same binary (`fenpod sumex-staging write|verify`, `fenpod tardoc-validate`), so they ship inside `fenpod-pro-<os>-<arch>` — there is nothing separate to publish.

## Checklist

1. **Version:** the release tag is injected into the host binary (`-X main.version`), so `version` in `packages/fenpod/cmd/fenpod/main.go` is only the default for untagged builds: set it to the version being released. Bump `Version` in `packages/fenpod-agent/internal/version/version.go` when the agent changed, and `MinAgentVersion` in `packages/fenpod-core/protocol/protocol.go` when the agent protocol changed. Update the root **`CHANGELOG.md`** (the only changelog).
2. **CI:** push a branch and confirm **`.github/workflows/ci.yml`** is green, or run the same jobs locally with **`./scripts/ci-local.sh --parallel`** (clean checkout of `HEAD`, CI's Go version; Windows/macOS runner jobs excluded). On GitHub, the Linux jobs run on every pull request and push to `main` (documentation-only changes are skipped); the macOS and Windows jobs run on the weekly schedule or from *Run workflow* (`workflow_dispatch`).
3. **Offline checks:** `./scripts/run-tests.sh` (Go only); optionally `./scripts/e2e-qemu-local.sh` on a host with QEMU + ISO.
4. **Git tag:** e.g. **`v0.1.0`** on the commit you publish (monorepo tag).
5. **Build + publish:** pushing the `v*` tag runs **`.github/workflows/release.yml`**: host tests, then `FENPOD_VERSION=<tag> ./scripts/release-assets.sh` (4 host binaries with the tag injected as `main.version`, `fenpod-runtime-<version>.tar.gz` with guest assets + Windows agents, one `SHA256SUMS`), then `gh release create --generate-notes`. Dry-run locally with `FENPOD_VERSION=v0.1.0 ./scripts/release-assets.sh`. Licensing: Apache-2.0; full text in **`LICENSE`**, attribution in **`NOTICE`** (**Copyright 2026 Inoyu**).
6. **Redeploy the site after tagging:** fenpod.com serves `image-manifest.json`, `image-manifest.json.sig`, the catalog and `install.sh` copied from this repository's `main` at site-deploy time. Once the release commit is on `main`, run the site's *Deploy* workflow (*Run workflow*, `workflow_dispatch`) and check that `https://fenpod.com/image-manifest.json.sig` is served; otherwise `fenpod update` on the new version refuses the image list ("signature check failed"). The site build stops if the manifest is present without its `.sig`.

After a **tagged tarball** exists on GitHub, you can add a stable **`url` + `sha256`** to **`packaging/homebrew/fenpod-go.rb`** so **`brew install "$USER/local/fenpod-go"`** (after copying the updated formula into the local tap again) works without **`--HEAD`**.

**Operator install docs:** **`packaging/README.md`** (canonical), repo-root **`install.sh`** (curl / clone entrypoint → **`packaging/install.sh`**; Go build or release binary), and the docs site **`/install`**. Public URL: **`https://fenpod.com/install`**.

**Do not publish Sumex validator binaries.** Release binaries contain only Fenpod code and bundled metadata (schemas, manifest JSON URLs, etc.). Sumex `.exe` files stay in gitignored **`bin/sumex-staging/`** on each developer machine.
