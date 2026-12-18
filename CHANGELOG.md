# Changelog

## v0.1.2 — unreleased

Host CLI 0.1.2, guest agent 0.1.3.

### Faster
- The wait before the first software install follows what Windows is doing (setup, servicing and installer activity) instead of which processes exist.
- winget in the guest downloads directly instead of through Delivery Optimization, which stalled for a minute on some servers.
- Prepared install media is reused when a VM is destroyed and rebuilt.
- The driver ISO is not downloaded again when its driver folders are already extracted.
- VM size follows the project's resource profile (`runtime.resource_profile`), within what the host has.
- `project up` ends with "Where the time went", one line per phase.

### Changed
- `fenpod stop-vm` shuts Windows down cleanly and waits for it; `--force` keeps the immediate power cut. It used to cut the power every time.

### Fixed
- Per-user winget packages install for the signed-in user; package manager steps have time limits and their whole process tree is stopped when one is hit.
- A VM no longer goes to sleep during a long install.
- An Intel Mac gets a plain message naming the supported computers; the installer picks the right build under Rosetta.
- Large downloads show progress.

### Extension points
- Saved installs (`ext.InstalledDiskCache`) and partial driver downloads (`virtio.RegisterDriverTreeFetcher`). Community registers neither and behaves as before.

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
