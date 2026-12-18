# Python host: history note

The host CLI is the Go `fenpod` binary (`packages/fenpod`). An earlier Python implementation of the host, with its pytest suites, pipx/PyPI install paths and helper scripts, was replaced step by step and removed on 2026-11-17, before this repository's public history starts. Nothing in this repository needs Python.

This page replaces the former migration plan (`host-python-to-go-migration.md`) and deprecation log. It keeps only what a reader of older notes may still need.

## What replaced what

| Was (Python host) | Now (Go host) |
|-------------------|---------------|
| pipx / PyPI install; `install.sh --python`, `--pypi`, `--venv-only` | `./install.sh` (Go build from a checkout, or the GitHub Release binary); `packaging/homebrew/fenpod-go.rb`. The old flags exit with an error |
| `FENPOD_HOST_IMPL=python` | Rejected by `install.sh`, `scripts/fenpod` and `scripts/e2e-qemu-local.sh` |
| pytest suites, `scripts/host-parity.sh` | `./scripts/run-tests.sh` (Go only), `scripts/host-contract.sh`; live VM: `./scripts/e2e-qemu-local.sh` |
| `host-pytest` deploy steps | `host-check` (declarative TOML) or `host-script`; `fenpod project verify` fails on `host-pytest` with a clear error |
| Python helper scripts (JSON, PowerShell validation, ISO pick, agent gate, UI bridge) | `fenpod json get\|exists`, `fenpod validate-powershell`, `fenpod image pick-iso`, `fenpod agent-gate-checklist`, `fenpod guest-agent ui-bridge` |
| Catalog signing and ISO research scripts | `fenpod catalog sign\|refresh-publish`, `fenpod image research-releases\|analyze-iso-drop` (Fenpod Pro maintainer commands) |
| Playwright Chromium helper for the Microsoft ISO picker | chromedp drives a locally installed Chrome/Chromium (browser fallback: Fenpod Pro) |
| `fenpod test-host`, TARDOC pytest | `fenpod tardoc-validate` (Fenpod Pro) |
| `sumex-staging-manifest` | `fenpod sumex-staging write\|verify` (Fenpod Pro) |
| OCR for install-phase detection (`fenpod[ocr]`) | Template matching with alpha masks only; `FENPOD_INSTALL_PHASE_OCR` has no effect |
| `packages/fenpod-orchestrator/windows-vm/`, `QEMU.md`, `DUAL_BACKEND.md` | `packages/windows-vm/`, [docs/qemu.md](../qemu.md), [dual-backend-history.md](dual-backend-history.md) |

## Design rules carried over

The migration plan listed behaviour the Go host had to keep. These rules still hold:

- **Fail closed.** Partial success is failure; overrides are explicit (`FENPOD_SETUPCOMPLETE_WARN_ONLY`, `FENPOD_PROVISIONING_ALLOW_PARTIAL`, `FENPOD_APPLY_HEALTH_GATE_WARN_ONLY`).
- **Failures must be debuggable:** headline, every error line, log paths, guest log tails and the agent `/ui/`.
- **Two HTTP channels:** artifact HTTP on `:18765` for bulk files and progress, agent HTTP on `:18080→8080` for control. The agent is not a file server.
- **Install handoff is a policy state machine**, not "eject the ISO": see [docs/qemu.md](../qemu.md).
- **Guest exec is agent-only.** WinRM is not coming back: see [agent-ps-migration.md](agent-ps-migration.md).
- **SetupComplete must finish before catalog apply.** An existing disk never re-runs it; recreate with `--from-scratch`.
- **Declarative projects are the product.** Workloads live in projects and catalog overlays, not in the CLI: see [generic-projects.md](generic-projects.md) and [ADR 0002](adr/0002-cli-ux-declarative-state.md).
- **Tests are the behavioural spec**, and a from-scratch VM run is the release gate: see [docs/e2e-local.md](../e2e-local.md).
