# Python host deprecation (Phase 6)

> **Status: complete — the Python host was removed on 2026-11-17** (commit `e4bd6dc`, "remove the Python orchestrator").
> `packages/fenpod-orchestrator`, the PyPI distributions (`fenpod`, `sumex-ref-env`, `tardoc-engine`),
> `requirements*.txt`, `pytest.ini`, `.python-version`, and all repo Python scripts are gone. `FENPOD_HOST_IMPL=python`
> is rejected everywhere; the only host CLI is the Go `fenpod` (`./scripts/build-fenpod.sh` → `bin/fenpod`, dispatched
> by `./scripts/fenpod`; release binaries via `./scripts/release-edition.sh community|pro` → `dist/fenpod-host/`).
>
> | Was (Python) | Now (Go) |
> |--------------|----------|
> | pipx / PyPI `fenpod`, `install.sh --python/--pypi/--venv-only` | `./install.sh` (Go build or GitHub Release binary); `packaging/homebrew/fenpod-go.rb` |
> | `fenpod test-host`, TARDOC pytest | `fenpod tardoc-validate` (Pro) |
> | `sumex-staging-manifest` | `fenpod sumex-staging write\|verify` (Pro) |
> | Playwright Chromium helper (`image install-browser`) | chromedp drives a local Chrome/Chromium; `fenpod image install-browser` only reports it |
> | Python helper scripts (JSON, PowerShell validation, ISO pick/research/analyze, catalog signing, agent gate, UI bridge) | `fenpod json get\|exists`, `fenpod validate-powershell`, `fenpod image pick-iso\|research-releases\|analyze-iso-drop`, `fenpod catalog sign\|refresh-publish`, `fenpod agent-gate-checklist`, `fenpod guest-agent ui-bridge` |
> | `host-pytest` deploy steps | `host-check` (declarative TOML) / `host-script` |
> | pytest suites, `scripts/host-parity.sh` | `./scripts/run-tests.sh` (Go only), `scripts/host-contract.sh`; live: `./scripts/e2e-qemu-local.sh` (Tier 2 via Go CLI, `--skip-vm`) |
> | `packages/fenpod-orchestrator/windows-vm/`, `QEMU.md`, `DUAL_BACKEND.md` | `packages/windows-vm/`, [docs/qemu.md](../qemu.md), [dual-backend-history.md](dual-backend-history.md) |
>
> The rest of this page is kept as the historical record of the deprecation; commands below have been updated where they would otherwise fail.

The **default host CLI** is the Go binary (`packages/fenpod`). The PyPI package
**`fenpod`** (`packages/fenpod-orchestrator`) remains available for:

| Surface | Why Python remains |
|---------|-------------------|
| Sumex / TARDOC workloads | Domain packages stay Python |
| `fenpod test-host` | Pytest runner |
| Playwright Chromium helper | `fenpod image install-browser` shells to Python |

## Install Go host

```bash
./packaging/install.sh             # Go build from a checkout, else GitHub Release binary
./packaging/install.sh --go        # require a Go build
./packaging/install.sh --release   # prebuilt release binary (the old --python is rejected)
./scripts/build-fenpod.sh
brew install --HEAD ./packaging/homebrew/fenpod-go.rb
./scripts/release-fenpod-host.sh   # dist/fenpod-host/fenpod-<os>-<arch> + SHA256SUMS
```

CI uploads the same multi-arch directory as a workflow artifact on every `fenpod-host` job.

Repo-local `./scripts/fenpod` and `scripts/e2e-qemu-local.sh` use Go only
(`FENPOD_HOST_IMPL=python` is rejected since 2026-11-17).

## Removal criteria

Do not remove the orchestrator package from CI or PyPI until:

1. Live G3.6 passes — **done** 2026-10-09 (`FENPOD_HOST_IMPL=go` from-scratch + apply-guest + Tier 2 on `fenpod-test-arm64`)
2. Docs / Homebrew / install scripts point at Go by default (R4) — **landed**
3. Sumex/TARDOC entrypoints do not require the Python `fenpod` Click app — **done** 2026-11-17 (`fenpod tardoc-validate`, `fenpod sumex-staging`); Python removed

## R3 waiver (CI mirror) — partially shrunk 2026-10-09

Keep Python pytest + PyPI for Sumex/TARDOC / `fenpod test-host` (criterion 3).
Host-surface CI smokes moved off the Click app:

| Was (Python host) | Now |
|-------------------|-----|
| `run-tests.sh --setup-host` | Go `bin/fenpod` / `scripts/fenpod` |
| `run-tests.sh --smoke` (validate/apply-state) | Go host |
| CI `test` job host smokes | `fenpod-host` + Go `--smoke` on 3.12 ubuntu |

Still Python in CI: orchestrator/sumex/tardoc pytest, split-package install,
qemu-linux launch-argv parity tests. Do not drop PyPI until criterion 3.

## Offline closeout (2026-10-07)

Landed without live VM destroy:

- Go default for `./scripts/fenpod`, `install.sh` (toolchain present), Homebrew `fenpod-go.rb`
- Guest apply: catalog-plan + `guest_script` / `guest_url_catalog` / `agent_task` / `agent_upgrade`
- Observability: `ui.log`, guest-control NDJSON, failure diagnostics
- `doctor --from-scratch`, create-vm flag aliases, env parity (`VM_HOSTNAME`, `GUEST_URL_CATALOG_*`)
- `host-parity.sh --phase 6` (now `scripts/host-contract.sh`) + `go-host-smoke`

## Live G3.6 (2026-10-09)

Proven on Apple Silicon with Go host:

```bash
# Safe readiness check (no wipe):
./scripts/e2e-qemu-local.sh --preflight

# Live G3.6 (DESTROYS VM disk under ~/.fenpod/qemu/):
FENPOD_E2E_ALLOW_DESTROY=1 \
  ./scripts/e2e-qemu-local.sh --from-scratch --apply-guest
```

`e2e-qemu-local.sh` defaults to `FENPOD_HOST_IMPL=go`. The script auto-picks
`WINDOWS_ISO` from iso-drop (arch-aware) when unset. Stop other QEMU VMs that
bind the same hostfwd ports (18080 / 3389 / 34228) before create-vm.

Live scars addressed in the same pass:

- IIS on ARM64: native app pools (`enableEmulationOnWinArm64:false`) + AspNetCoreModuleV2 registration
- Agent `PUT /v1/files`: Windows-safe replace (rename-over-existing / AV locks)

