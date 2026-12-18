# dev-minimal

Generic **Windows 11 Pro** guest for testing desktop and web apps from **macOS or Linux** hosts (QEMU + shared harness folder).

## Quick start

```bash
cd /path/to/fenpod
./scripts/fenpod project up --project projects/dev-minimal --from-scratch
```

After the VM is running and guest-ready:

```bash
./scripts/fenpod project up --project projects/dev-minimal --apply-guest
```

## Declarative state

[`state/target.yaml`](state/target.yaml) installs **`bundle:windows-app-testing`** from the public catalog (WinGet, WebView2, VC++ redists, Git, .NET 8 desktop + SDK, Chrome, Notepad++) plus PowerShell 7 and Windows Terminal.

Discover alternatives:

```bash
fenpod catalog search "app testing"
fenpod catalog show bundle:windows-app-testing
fenpod image search arm64
```

## Related examples

- [`examples/state/windows-app-testing.yaml`](../../examples/state/windows-app-testing.yaml) — same bundle, copy-paste template
- [`examples/state/dev-win11pro-catalog.yaml`](../../examples/state/dev-win11pro-catalog.yaml) — heavier **Visual Studio Community** workload
