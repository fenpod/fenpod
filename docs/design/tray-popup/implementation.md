# Selected tray design: Progress first

> **Fenpod Pro feature — design note.** The popup card described here is part of the Pro guest agent (private Pro overlay; `popup_layout.go` and `popup_windows.go` are not in this repository). The Community agent shows a status icon with a tooltip and a menu (opt-in with `FENPOD_AGENT_TRAY=1`).

Selected in the design review: **Progress first**, with **14 DIP overall** and **10 DIP task** tracks. The preceding README and SVGs document an earlier phase-first exploration.

The implemented card puts “Overall deployment” and “Windows setup” beside a 32 DIP overall percentage. Its thick overall track is followed by the phase N/M label, task name and percentage, task track, waiting/detail hint, warning pills, bounded details and a short installer inset. The header contains the product name and explicit state; the footer says “Click to dismiss.” Phase segments are omitted in this selected direction. Metadata remains in the existing detail lines rather than being extracted through English-prefix parsing into the footer.

Geometry: 380 DIP outer width, 20 DIP horizontal padding, 10 DIP corner radius, 12 DIP work-area clearance. Segoe UI uses 12 DIP secondary text, 14 DIP semibold task text, 19 DIP semibold heading and 32 DIP semibold percentage. Fonts fall back to the stock GUI font. Colors match the approved light card; Windows high-contrast colors override them. Automatic dark-mode adaptation from the design preview is not implemented in this version.

## Code boundaries

- `popup_layout.go`: platform-independent measured layout, exact percentage columns, Unicode-safe ellipsis, wrapping chips, detail/log height limits, and smaller-work-area budgets. One rectangle list drives both sizing and painting.
- `popup_windows.go`: GDI font metrics and drawing, buffered painting, round regions, thread-local DPI awareness support, notification-icon monitor selection and work-area anchoring. Font and region failures degrade to stock fonts and square shapes. No shadow/layered window, WebView or new runtime dependency.
- `palette.go` / `icon_pixels.go`: one RGB palette converted separately to COLORREF and BGRA; waiting/idle icon bars use dark ink for contrast.
- `tray_windows.go`: preserves transient/live state plumbing and popup styles. Explicit `MA_NOACTIVATE` preserves click delivery without activation. Clicking a live popup now records dismissal through the existing `Panel.Toggle`, so it does not immediately return on the next poll. No change to `Summarize`, `Tracker`, HTTP polling or status fields.

The log is at most two wrapped lines. Details are at most eight wrapped lines, with ellipses; optional log/details yield first when the work area is short. Extremely small displays clip the compact card to the work area. No scrolling or new focusable controls are introduced.

## Verification

See the [Windows compatibility audit](windows-compatibility.md) for supported API baselines, DPI fallbacks and native Windows CI coverage.

Portable layout tests cover 100/125/150/200% DPI, text nonoverlap, separate waiting hints and task names, warning wrapping, bounded details, Unicode truncation, no-progress states and palette conversion. The existing tray tests cover status/panel lifecycle behavior. Cross-compilation checks cover Windows ARM64 and AMD64.

Actual Windows rendering, mixed-monitor DPI transitions, high-contrast visuals, SYSTEM-launched interactive-session behavior and foreground-window preservation require guest validation. A successful cross-build does not prove those behaviors. This change is not deployed to a guest by the design review.

## Win32 references

- [DrawTextW measurement and wrapping](https://learn.microsoft.com/en-us/windows/win32/api/winuser/nf-winuser-drawtextw)
- [Thread-local DPI awareness](https://learn.microsoft.com/en-us/windows/win32/api/winuser/nf-winuser-setthreaddpiawarenesscontext)
- [GDI rounded regions](https://learn.microsoft.com/en-us/windows/win32/api/wingdi/nf-wingdi-createroundrectrgn)
- [Window region ownership](https://learn.microsoft.com/en-us/windows/win32/api/winuser/nf-winuser-setwindowrgn)
