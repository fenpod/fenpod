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
- A software install no longer starts Windows servicing by itself: the check for winget looks for the program on disk first.
- After a new Windows install, the wait before the first restart ends as soon as Windows has unloaded its servicing stack, which it does once no work is left (about a minute sooner than the fixed three-minute wait, which remains the fallback). `FENPOD_SERVICING_UNLOAD_SIGNAL=0` restores the fixed wait.
- WebView2 is not installed again on Windows 11, where it is already present but hidden from winget (about 80 seconds). Packages can declare how to recognise an existing install with `installed_when`; the catalog does so for WebView2, PowerShell 7 and Windows Terminal.
- Checking a list of winget packages that are already installed asks winget once for the whole list, not once per package, and winget itself is found without a two-second PowerShell search.
- `project up` no longer ends with a fixed 6-second wait: it waits until the guest has read the final status, or not at all when nothing in the guest reads it. "Where the time went" now adds up to the whole run.
- The time limit of a software install follows its packages (it was one hour for everything); Visual Studio gets its own.
- A release install keeps downloaded Windows ISOs, the prepared install image and the caches when Fenpod is upgraded (`~/.fenpod/data`). They used to sit inside the versioned runtime folder and were downloaded and built again.
- `scripts/speed-check.sh` measures a build and a rebuild on your own computer.

### Changed
- `fenpod stop-vm` shuts Windows down cleanly and waits for it; `--force` keeps the immediate power cut. It used to cut the power every time.
- `fenpod update` and the official remote catalog are used only with a valid signature; a failed update leaves the files on the computer unchanged. `fenpod trust verify` finds the `.sig` file next to the catalog by itself.
- `create-vm` and `automate` size the VM like `project up` (they used a fixed 4 GB and 4 CPUs).
- Projects can declare hints for their own packages in the `hints` section of a catalog merge file.

### Fixed
- Per-user winget packages install for the signed-in user; package manager steps have time limits and their whole process tree is stopped when one is hit.
- A VM no longer goes to sleep during a long install.
- An Intel Mac gets a plain message naming the supported computers; the installer picks the right build under Rosetta.
- Large downloads show progress.
- A new Windows install no longer fails now and then with "guest protocol check: /v1/info unavailable". Windows starts the agent's setup twice on first boot; the second start took the working agent down for a few seconds, just as the host began to use it. The second start now leaves a working agent alone, and the host waits through a short agent restart.
- winget works on a Windows without the Visual C++ runtime. A project whose first package came from winget failed with exit 0xC0000135 unless `vc-redist-x64` was listed before it.
- A winget id that does not exist is an error. It was reported as "already present", so a misspelled package looked installed.
- The check for "already installed" works on the first winget call of a new Windows (it failed on the unaccepted source agreements).
- The guest status names what is happening now ("Software install" once Windows is set up, phases and tasks in words) and shows the program being waited on without its folder path. Its progress no longer jumps back to "first restart" while the VM is saved after the software install, and a wait for a restart reads "Windows is restarting" instead of a request error.
- Rebuilding a running VM no longer fails now and then with "still running after stop": a VM busy with disk I/O can take more than five seconds to end, and Fenpod now waits for it (up to 30 seconds).
- Stopping `fenpod` (Ctrl-C) or a host time limit stops the install running in the VM instead of leaving it behind.
- A second software install is refused while one runs in the same VM.
- A saved install with software is found again on rebuild (its key changed after the files were copied to the guest).
- `catalog show bundle:<id>` works with the name `catalog search` prints; `image recommend` says when it suggests a free evaluation edition.
- The Homebrew formula installs the guest files with the program; a brew-installed `fenpod` used to fail to find them.
- `image list` finds ISOs in linked folders.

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
