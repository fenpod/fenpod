# Fenpod agent tray status card

> **Fenpod Pro feature — design note.** The popup card described here is part of the Pro guest agent (private Pro overlay; `popup_layout.go` and `popup_windows.go` are not in this repository). The Community agent shows a status icon with a tooltip and a menu (opt-in with `FENPOD_AGENT_TRAY=1`).

**Selected design:** Progress first with 14 px overall and 10 px task bars. See [the implementation record](implementation.md). The proposal and SVG sketches below are the earlier exploration; they are not the selected layout.

Design proposal, 2026-10-27. Scope: paint, layout, font and icon palette only. No changes to polling, Summarize, Tracker, Panel lifecycle or status protocol. Mockups are illustrative content, not captures of a running guest.

## Visual specification

An opaque, cool-white card, 380 logical pixels wide at 96 DPI, with 16 px inner padding, a 1 px #CBD5E1 border and 10 px corner radius. Remove the full-height accent stripe. A small colored status dot and explicit state label identify the state; numbers and task names carry the hierarchy. No animation, gradient, glass, or decorative cube. A quiet “Fenpod” application label uses the UI font, not a recreated brand wordmark. This avoids both a bundled font dependency and an illegible cube at tray scale.

All dimensions below are DIPs; multiply by dpi/96 once at layout boundaries. Width includes the custom border. Content width is 348. Height is content-driven, never a fixed blank card. Edge clearance is 12. Typical progress card is 330–410 high; simple warning is 190–250.

```text
┌─────────────────────────────────────────┐
│ Fenpod                  ● Busy  │ 12 / 18
│ Windows deployment                      │ 18 / 24 semibold
│ [Reboot pending] [Setup incomplete]      │ optional pills
│                                         │
│ Phase 3/5 · Windows updates              │ 13 / 18 semibold
│ ━━━━━  ━━━━━  ═════  ─────  ─────        │ 4 high
│ Overall                            62%  │ 13 + 22 semibold
│ ━━━━━━━━━━━━━━━━━━━━━────────────────   │ 8 high
│ Installing cumulative update       34%  │ 14 / 20 + 14 semibold
│ ━━━━━━━━━━━──────────────────────────   │ 6 high
│ Applying Windows packages               │ optional hint, 13 / 18
│                                         │
│ Agent … · up …                          │ details, 13 / 18
│ Elapsed …                               │ preserve source order
│ ┌ Installer output ───────────────────┐ │ optional, 10 padding
│ │ CBS: processing package …           │ │ max 2 lines
│ └─────────────────────────────────────┘ │
│ Click to dismiss                        │ 12 / 18
└─────────────────────────────────────────┘
```

Typography: Segoe UI is the reliable guest default; Inter may be selected only if already installed and its actual face verified. Do not download or bundle it for this card. Use 400 and 600 weights; headline 18, overall percentage 22, task 14, phase/detail/hint 13, identity/state/chips/footer/log 12. Sizes are pixel character heights at 96 DPI, not points; CreateFont uses negative scaled heights. Line boxes are minimums: expand to actual font metrics. This is an explicit native UI adaptation of the Inter brand direction. No attempt to emulate OpenType website features through GDI.

Spacing: identity → title 6; title → chips 10; chips → progress 16 (title → progress 16 without chips); phase → segments 6; segments → overall row 12; row → bar 6; overall bar → task row 12; task bar → hint 6; progress → details 16; details → log 12; log/detail → footer 12. Pills are minimum 22 high, 8 horizontal padding, radius 11, 6 horizontal/vertical gaps. Allocate at least two chip rows; wrap labels within card width rather than dropping warnings. Current Summarize emits at most two labels. Future excess chips must produce a visible “+N warnings” indicator, not silent disappearance.

Reserve a right-aligned percentage column measured with “100%” in its own font, plus 12 gap. Labels wrap to at most two lines in the remaining width. Never paint both into the same rectangle. TaskLabel remains visible; TaskHint is a separate line below its bar, up to two lines, omitted only when identical to TaskLabel. This fixes today's firstNonEmpty(TaskHint, TaskLabel) replacement of task identity.

Headline: when structured progress is present, use the stable presentation title “Windows deployment”; existing popTitle remains the title for non-progress and transient notifications. This avoids repeating the percentage/task headline above the same fields. No prefix parsing or rewriting status data. Phase label keeps zero-based PhaseIndex conversion in phaseStepperLabel. For 1–8 valid phases, show 4 px segments with 4 px gaps: past solid blue, current blue outline, future neutral. Current phase is not represented as completed. Above eight phases show the exact N/M label only; do not squeeze or aggregate into misleading segments. Without valid count, show phase name only. No phase name/count means omit this block.

Bars: capsule track with radius half height, fill width from clamped actual percentage. Clip the fill to the track shape; do not enforce a minimum fill width that exaggerates small percentages. Zero draws no fill; 100 fills exactly. Overall stays brand blue during Waiting; only status and task fill become amber. In a hypothetical warn/offline progress frame, preserve known percentages without implying advancing progress and use the stronger state on status/task. No invented ETA or fake indeterminate movement when progress is absent.

Details: retain the existing capDetails six logical lines and source order; display in secondary type, maximum eight wrapped lines. End-ellipsize overflow with a visible “More details in agent status” note. Avoid selecting important data by English string parsing. Log inset uses #F1F5F9, 6 radius, label “Installer output,” and at most two wrapped text lines; normalize CR/LF to spaces for this preview. Retain full LogTail in the model; existing Summarize already truncates it to 160 bytes. Never substitute logs for TaskHint/blockers. Empty optional blocks have no spacer.

On a short work area, reduce log first, then detail budget; keep state, warnings, phase, percentages and task. Clamp card bounds to work area. If even those cannot fit, omit segments and hint, truncate labels with ellipses, and display a visible condensed-details indication. No off-screen content. Footer is a quiet affordance, not a button; the whole card remains click-dismiss.

## Colors and state matrix

COLORREF is 0x00BBGGRR, unlike the BGRA packed icon buffer. Prefer one shared RGB struct with colorRef() and bgra() conversions, not two tables of hand-reversed literals.

| Role | Hex | COLORREF |
|---|---|---|
| Surface | #F8FAFC | 0x00FCFAF8 |
| Primary text | #0F172A | 0x002A170F |
| Secondary text | #475569 | 0x00695547 |
| Border / track | #CBD5E1 | 0x00E1D5CB |
| Log surface | #F1F5F9 | 0x00F9F5F1 |
| Busy / overall | #2563EB | 0x00EB6325 |
| Waiting | #F59E0B | 0x000B9EF5 |
| Warn (semantic extension) | #EA580C | 0x000C58EA |
| Offline | #EF4444 | 0x004444EF |
| Idle / OK | #10B981 | 0x0081B910 |
| Pill background | #FFF7ED | 0x00EDF7FF |
| Pill text / border | #9A3412 / #FED7AA | 0x0012349A / 0x00AAD7FE |

State words use primary text, not small bright colored text. Colored dots/bars are redundant cues; orange and amber must never be the only distinction. These surfaces and semantic extension should be documented beside the existing brand palette, not treated as replacement brand colors.

| State | Visible label | Progress / absent progress | Chips / log |
|---|---|---|---|
| Idle | Ready | No bars; retain supplied completion/ready title | Preserve supplied chips/log; do not invent “deploy complete” |
| Busy | Busy | Dual bars when Present; otherwise original task headline | Warning pills remain orange; do not relabel entire card Warn |
| Waiting | Waiting | Busy + Progress.Waiting; amber task, blue overall, explicit waiting hint | Blocker stays above details |
| Warn | Attention | Existing headline explains reboot/setup/failure; normally no progress | Warm pills, short log if supplied |
| Offline | Offline | Existing not-responding title/body; no fabricated progress | Error detail can wrap; no stale log invented |

Waiting is a presentation state, not a new Level: use IconForView's precedence (Offline/Warn before Busy+Waiting). For transient notes use their Level and supplied title/body. Terminal completion/failure already suppresses Progress.Present in Summarize: do not resurrect bars.

Tray icons: keep the current rounded plate/three-bar glyph; it is a status glyph, not a replacement brand logo. Change iconPlate to the same five RGB accents above. For amber/green plates use #0F172A bars for stronger contrast; blue/orange/red retain white. Verify actual 16/20/24/32 px raster output on both light/dark taskbars. A cube redesign is deliberately outside this proposal.

## Before → after information architecture

| Existing | Proposed |
|---|---|
| Percentage/task repeated in headline and progress | Stable progress title; one dominant overall number |
| Equal-sized overall/task numbers | 22 px overall, 14 px task; fixed number columns |
| Hint replaces task label | Task label plus separate hint |
| Single chip row silently drops overflow | Measured wrapping; explicit overflow indication |
| Current phase painted like completed phase | Current outlined segment plus exact N/M text |
| 5 px full-height accent stripe | Quiet status dot + word, same accent as tray |
| Unbounded wrapped body/log geometry | Bounded details and two-line log with ellipsis |
| Paint and measure independently advance y | One layout result consumed by paint |

All structured fields stay. Drop only the decorative stripe, duplicated progress headline, and excess preview text; no source data is removed. Preserve the seven-second transient timer, live update/dismiss behavior, icon/menu actions, and non-activation contract.

## Implementation plan

1. Add build-neutral palette definitions (e.g. tray/palette.go). Route icon_pixels.go:iconPlate and tray_windows.go:levelColor/accentColor through the same state selection. Reuse IconKind/IconForView from progress_layout.go. Remove duplicate color literals. Keep icon fallback behavior in icons_windows.go.
2. Add popup_layout.go with plain layout inputs, text measurer interface, rectangle/text blocks and output Height. A Windows adapter measures with DrawText(DT_CALCRECT), the selected font and the exact draw flags/width. Store explicit rectangles for title, chips, labels, percentages, tracks, hints, details, log and footer. All wrap/truncation decisions happen here. No HTTP/status fetches or GDI handles in the portable geometry model.
3. Replace popupWidth/popupPad/etc. with a logical metrics struct: width 380, padding 16, edge 12, radius 10, overallTrack 8, taskTrack 6, stepper 4, pillMinHeight 22. Remove popupBar. Make measurePopup a thin layout builder returning/storing PopupLayout; paintPopup consumes it without advancing its own y cursor. Retire independent drawLabelPct measurements. Rebuild on content, DPI, font, work-area or theme changes, not only showPanel's current content comparison.
4. In Run/createFont, create the five needed font roles once per DPI (reuse same size/weight handles). Fallback to Segoe UI and then a borrowed stock GUI font if creation fails; never delete borrowed handles. Select/restore GDI objects and delete owned fonts, brushes, pens, regions and buffers on teardown/rebuild. Set transparent text background over an opaque filled surface. Respect system font smoothing settings; no layered alpha behind ClearType text.
5. Replace wsPopup|wsBorder with wsPopup and draw the 1 px border inside the client area, so width and measurement agree. Use solid-brush GDI RoundRect for pills/tracks, with a small helper for clipped fills. For the window itself use CreateRoundRectRgn/SetWindowRgn at final physical dimensions; ellipse width/height are twice radius. Apply again on size/DPI changes. Successful SetWindowRgn transfers ownership to Windows; delete only on failure. Failure produces a square bordered card. GDI region edges may be aliased at 100%: accept this rather than introduce a renderer.
6. A soft shadow is optional polish, not acceptance criteria. Request a system drop shadow only if it works on the dedicated popup class/target guest; do not apply class effects to the hidden message window. Do not add a second shadow window or per-pixel layered rendering. DWM corner preference is only a hint and is not the rounding strategy for VM guests. The supplied mockups deliberately have no shadow.
7. showPanel selects the notification icon's monitor using Shell_NotifyIconGetRect when available, then MonitorFromRect/GetMonitorInfo(rcWork). Fall back to primary work area if the icon is unavailable, not the cursor (which may be elsewhere). Keep bottom-right anchoring with 12 px gap; clamp signed coordinates including negative origins. Handle API failure with a valid fallback rectangle. Refresh on display/work-area/DPI changes. Audit existing process DPI awareness before adding any setting; configure per-monitor awareness before window creation only for the tray process, never change the service globally. Scale fonts and geometry together and handle WM_DPICHANGED by rebuilding and re-anchoring.
8. Preserve WS_EX_TOPMOST|WS_EX_TOOLWINDOW|WS_EX_NOACTIVATE, SWP_NOACTIVATE, current WM_MOUSEACTIVATE behavior and all timers/Panel state transitions. No focusable close button, SetForegroundWindow or activation call for the popup. Test in the existing SYSTEM-launched interactive session; do not move UI into session 0.
9. On high-contrast mode, resolve surface/text/border/track via GetSysColor and SPI_GETHIGHCONTRAST; use solid system highlight for bars and explicit state words. Disable decorative chip fills, use visible outlines, preserve text. Invalidate on WM_SETTINGCHANGE/WM_THEMECHANGED. Owner-drawn GDI text is not automatically an accessible UI Automation tree: this visual proposal does not claim screen-reader support; retain tray tooltip and command-line status access.

## Verification when implementing

- Pure layout fixtures: all five states; no progress; empty optional fields; two long chips; long Unicode task/hint; 0/1/99/100%; invalid and >8 phase counts; short work area. Assert nonoverlap, reserved percentage space, bounded height and identical measurement/paint rectangles.
- Existing tray tests remain green; add palette equality/conversion checks and icon raster review rather than golden tests of every coordinate. Cross-compile Windows ARM64 and AMD64.
- Guest visual review at 100/125/150/200%, mixed-DPI/negative-origin monitors, taskbar work-area changes, Inter absent, high contrast, font/region allocation failure. Inspect GDI handle count over repeated polling updates and resize cycles.
- Confirm foreground HWND is unchanged when auto-showing/updating/click-dismissing; transient closes around seven seconds, live follows status, dismissal remains sticky for the same task. Test actual guest while CBS/DISM/WU runs. Desktop SVG previews cannot establish these behaviors.

## Platform references

Microsoft documents that DWM rounding is not guaranteed, including in virtual machines, and window regions prevent DWM corner rounding: [rounded corners](https://learn.microsoft.com/en-us/windows/apps/desktop/modernize/ui/apply-rounded-corners). Region ownership and coordinate rules: [SetWindowRgn](https://learn.microsoft.com/en-us/windows/win32/api/winuser/nf-winuser-setwindowrgn). These are alternatives, not effects to stack.

## Mockups

[Busy with structured progress](busy.svg) · [Warning without progress](warn.svg). SVG text uses Segoe UI with system fallbacks; exact glyph metrics depend on the viewing machine. The shapes, spacing and hierarchy illustrate the proposed GDI layout; Windows rendering validation remains required.
