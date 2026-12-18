# Tray popup Windows compatibility audit

> **Fenpod Pro feature — design note.** The popup card described here is part of the Pro guest agent (private Pro overlay; `popup_layout.go` and `popup_windows.go` are not in this repository). The Community agent shows a status icon with a tooltip and a menu (opt-in with `FENPOD_AGENT_TRAY=1`).

Audited 2026-10-27. This is an API/source audit plus build and portable-test coverage, not a claim that every Windows release has been exercised in a guest.

## Intended platform coverage

| Platform | Assessment |
|---|---|
| Windows 11, including current 25H2 / 26H2, x64 and ARM64 | Uses available desktop Win32 APIs; no release-specific DWM or shell internals |
| Windows 11 26H1 on its supported hardware | Same API compatibility expectation; this hardware-specific release is not an upgrade target for existing VM images |
| Windows 10 1607 and newer | Same GDI path; capability-tested DPI fallback handles lack of Per-Monitor v2 |
| Windows Server 2016/2019/2022/2025 with Desktop Experience and Explorer | Same desktop API expectation; 2016 falls back from PMv2 to PMv1 |
| Server Core, session 0, or no interactive Explorer shell | No tray UI is promised; these environments lack the required notification-area desktop |

Windows lifecycle support and application API compatibility are separate. Do not treat this table as recommending an unsupported Windows release. Microsoft’s [release information](https://learn.microsoft.com/en-us/windows/release-health/windows11-release-information) lists 26H2 as the current annual release and describes the special scope of 26H1. Go 1.21+ has a [Windows 10 / Server 2016 minimum](https://go.dev/wiki/MinimumRequirements); no Windows 7/8 compatibility is claimed.

## API decisions

- GDI text, solid brushes, bitmap buffering, regions and classic tool-window styles remain the rendering path. No DWM composition, GPU acceleration, WebView runtime or toast delivery is required. Rounded regions do not depend on Windows 11 automatic rounding, which is not guaranteed for VM windows.
- `SetThreadDpiAwarenessContext` and `GetDpiForWindow` are probed before calling. Their documented minimum is Windows 10 1607 / Server 2016. PMv2 requires 1703, so the context selection now tries PMv2, PMv1, then system awareness. If all fail, it retains the previous/default behavior. Only the locked tray OS thread is affected, and a successful override is restored.
- `Shell_NotifyIconGetRect` is documented since Windows 7 / Server 2008 R2. It is still optional here: failure uses the primary work area. Monitor coordinates stay signed, including negative monitor origins.
- Before querying the window DPI on another monitor, the entire temporary rectangle is now placed inside that monitor. Previously positioning its origin at the bottom-right edge could leave nearly all of it on an adjacent monitor and select the wrong DPI.
- Fonts have a stock fallback. Failed regions use square geometry. High-contrast mode uses system colors. No activation or foreground-window API is introduced for the popup.

## Verification and remaining gate

- Portable tests exercise DPI fallback selection/restoration tokens, monitor placement at negative origins and small work areas, percentage geometry, text separation, warning wrapping and Unicode truncation.
- Windows-native `TestNativePopupGDI` creates an **invisible** tool window, uses real Segoe UI/stock fonts and DrawText measurements at 100/125/150/200/300%, and exercises region creation/ownership. It does not need Explorer or show/activate a window.
- Existing Windows x64 CI runs this test through `go test ./...`. Added a tray-only `windows-11-arm` job for native ARM64 coverage, preserving the repository's existing main-only Windows CI policy. These CI changes have not been dispatched from this local audit. Runner labels are documented by [GitHub](https://docs.github.com/en/actions/reference/runners/github-hosted-runners); hosted image versions do not guarantee the newest Windows feature release.
- Local verification includes the portable tray suite and Windows AMD64/ARM64 full-agent builds and test-binary cross-compilation. Native Windows test binaries cannot run on the macOS host.
- Before calling this release visually verified, exercise a current Windows 11 ARM64 guest and an x64 desktop: 100–200% scaling, cross-monitor moves, RDP/display changes, high contrast, Explorer restart, DND enabled, foreground HWND unchanged during show/update/dismiss, seven-second transient lifetime and sticky live dismissal. SYSTEM launching must target the signed-in interactive session, not session 0. No guest deployment or Windows visual run was performed during this audit.

## Primary API references

- [DPI awareness contexts and PMv2 availability](https://learn.microsoft.com/en-us/windows/win32/hidpi/dpi-awareness-context)
- [SetThreadDpiAwarenessContext](https://learn.microsoft.com/en-us/windows/win32/api/winuser/nf-winuser-setthreaddpiawarenesscontext)
- [GetDpiForWindow](https://learn.microsoft.com/en-us/windows/win32/api/winuser/nf-winuser-getdpiforwindow)
- [Shell_NotifyIconGetRect](https://learn.microsoft.com/en-us/windows/win32/api/shellapi/nf-shellapi-shell_notifyicongetrect)
- [SetWindowRgn ownership](https://learn.microsoft.com/en-us/windows/win32/api/winuser/nf-winuser-setwindowrgn)
