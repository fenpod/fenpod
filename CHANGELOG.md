# Changelog

## v0.1.1 — 2026-12-18

Host CLI 0.1.1, guest agent 0.1.2.

### Fixed
- Install progress: the tray's bars now move during a software install (the host follows the guest's per-package steps); the popup title says "Software install" outside a from-scratch run.
- Tray: a finished deploy's message no longer hides a task that runs afterwards.
- `fenpod guest-agent ui-bridge` finds the VM's agent itself (no environment variables needed).
- `vm-input` uses the guest's real screen size, so clicks land where `vm-screenshot` shows.
- `<command> <subcommand> --help` (e.g. `fenpod project up --help`) prints help instead of "unknown flag".
- `guest-inventory` reports Windows 11 correctly (it said "Windows 10 … 6.3").
- Agent web UI: the Progress page rendered an error on every row.
- An interrupted ISO repack no longer leaves an ~18 GB work folder behind.
- Help text for `quickstart` (folder argument) and `apply` (`--plan FILE`).

## v0.1.0 — 2026-12-18

First public release.
