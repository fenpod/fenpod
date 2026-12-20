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
- The time limit of a software install follows its packages (it was one hour for everything); Visual Studio gets its own. Another package that installs Visual Studio needs `timeout_seconds`: the `visual_studio_packages` hint only lets other packages run beside it.
- A release install keeps downloaded Windows ISOs, the prepared install image and the caches when Fenpod is upgraded (`~/.fenpod/data`), and the prepared image is reused after the upgrade. They used to sit inside the versioned runtime folder and were downloaded and built again. Upgrading over several old versions keeps the files of the version in use; files whose name was already taken go to `~/.fenpod/data/.previous-<version>`. A deleted `~/.fenpod/data` is created again.
- `scripts/speed-check.sh` measures a build and a rebuild on your own computer. It touches only the VM it names.

### Changed
- `fenpod stop-vm` shuts Windows down cleanly and waits for it; `--force` keeps the immediate power cut. It used to cut the power every time.
- `fenpod update` and the official remote catalog are used only with a valid signature, including a copy cached by an older version; `update` checks the catalog and the image list before it writes either, so a failed update leaves the files on the computer unchanged. `--write-local` writes each file with its matching `.sig`. `fenpod trust verify` finds the `.sig` file next to the catalog by itself.
- `create-vm` and `automate` size the VM like `project up` (they used a fixed 4 GB and 4 CPUs).
- Projects can declare hints for their own packages in the `hints` section of a catalog merge file.
- `installed_when` conditions are checked by the agent service as SYSTEM: use HKLM keys and machine-wide paths. REG_DWORD and REG_QWORD values compare as decimal numbers.
- The documented Homebrew install goes through a local tap, as current Homebrew refuses a formula given by path. VMs and saved installs live under `~/.fenpod` whatever `FENPOD_HOME` says.

### Fixed
- On a Mac, a VM no longer slows down when its window is hidden or covered; a build could take about an hour instead of about 20 minutes. Fenpod turns App Nap off for QEMU in your macOS settings before it opens the window, and says so (see `docs/qemu.md` to undo it).
- Windows Setup on Apple Silicon no longer stops with error 0x80070002 when the network driver was only partly extracted from the driver ISO. Incomplete driver folders are extracted again, and install media built from them is not reused.
- `fenpod stop-vm` waits up to 10 minutes for Windows to shut down (it was 2) and returns as soon as it is off. Windows Update can hold a shutdown for minutes; the power was cut in the middle of an update.
- A software install through winget survives a lost internet connection: the guest waits for it to come back (up to 30 minutes per plan) and installs the package again. If it stays away, the error says so, and `project up` prints the command that continues without building Windows again. It used to fail with only `0x8a15004b`. When the connection works and the download still fails, the error says that instead.
- The wait for Windows to settle reports its progress every 30 seconds. It could go silent for minutes.
- A normal Windows start is no longer mistaken for Automatic Repair. A screenshot of the boot logo with its spinner, taken at the wrong moment, stopped a healthy install. Fenpod now looks for the words "Diagnosing your PC".
- `project up --from-scratch` on an existing VM keeps the record of what the VM is built from. It was deleted with the old VM, so saved installs (Pro) were neither kept nor reused, without a message.
- Per-user winget packages install for the signed-in user (waiting up to three minutes for the desktop sign-in after a restart; the agent writes that user's winget settings with the user's own rights); package manager steps have time limits and their whole process tree is stopped when one is hit.
- A VM no longer goes to sleep during a long install.
- The agent's check of the Windows Installer lock can no longer leave the lock held (which would block every later install).
- Windows is not considered quiet while a Windows Installer transaction is still open (for example an install resumed after a restart), so the next package no longer fails with error 1618 and Windows is not restarted in the middle of it. After a restart, the guest is ready only on a positive signal, not because its status stopped answering.
- Saving the VM for rebuilds never interrupts a slow shutdown with a reset; `project up --vm-only` only warns when the optional save cannot run.
- An Intel Mac gets a plain message naming the supported computers; the installer picks the right build under Rosetta.
- Large downloads show progress.
- A new Windows install no longer fails now and then with "guest protocol check: /v1/info unavailable". Windows starts the agent's setup twice on first boot; the second start took the working agent down for a few seconds, just as the host began to use it. The second start now leaves a working agent alone, and the host waits through a short agent restart.
- winget works on a Windows without the Visual C++ runtime. A project whose first package came from winget failed with exit 0xC0000135 unless `vc-redist-x64` was listed before it.
- A winget id that does not exist is an error. It was reported as "already present", so a misspelled package looked installed.
- The check for "already installed" works on the first winget call of a new Windows (it failed on the unaccepted source agreements).
- The guest status names what is happening now ("Software install" once Windows is set up, phases and tasks in words) and shows the program being waited on without its folder path. Its progress no longer jumps back to "first restart" while the VM is saved after the software install, and a wait for a restart reads "Windows is restarting" instead of a request error.
- Rebuilding a running VM no longer fails now and then with "still running after stop": a VM busy with disk I/O can take more than five seconds to end, and Fenpod now waits for it (up to 30 seconds).
- Stopping `fenpod` (Ctrl-C) or a host time limit stops the install running in the VM instead of leaving it behind, and says so only when the VM confirmed it.
- A second software install is refused while one runs in the same VM; the host's own retry of the running install waits for it instead, and a retry that arrives just after it finished gets its result rather than installing everything again.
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
