# Fenpod tray icons

Design source, 2026-10-28. **Option B: terminal status tile.** A shared rounded
plate and terminal chevron adapt the marketing mark to the notification area.
Ready retains the `>_` prompt; the other states replace its cursor with a compact
status cue. This is a functional tray adaptation, not a replacement marketing logo.

| State | Card label | Plate | Interior | Cue |
|---|---|---|---|---|
| idle | Ready | #10B981 | #0F172A | Resting underscore |
| busy | Deploying / Busy | #2563EB | #FFFFFF | Solid active cursor |
| waiting | Waiting | #F59E0B | #0F172A | Two pause bars |
| warn | Attention | #EA580C | #FFFFFF | Exclamation mark |
| offline | Offline | #EF4444 | #FFFFFF | Disconnect slash |

Waiting and Attention differ in hue, interior contrast, and geometry: two tall
parallel bars versus one stem and a separated dot. These cues remain present at
16 px. All states share the same 14 × 14 plate, 3 px corner radius, 1 px clear
margin, and 2 px chevron stroke on an integer-coordinate 16 × 16 grid. The pause
bars, warning stem/dot, and underscore are at least 2 px thick. No animation,
glow, shadow, gradients, text, or background matte is included.

The geometry is deliberately simplified at every size; larger masters add no
detail that disappears at 16 px. Each PNG is rendered directly from its SVG at
its target resolution, without downsampling a larger bitmap. Edge antialiasing
uses true alpha. Green and amber use dark ink to retain interior contrast.

## Files and regeneration

- `<state>/icon.svg`: five editable, flat SVG masters, 128 px intrinsic size,
  16-unit viewBox.
- `<state>/{16,32,64,128}.png`: twenty RGBA exports.
- `<state>.ico`: five optional containers with exact 16, 32, and 64 px renders.
- [contact-sheet.png](contact-sheet.png): all five states at native 32 and 16 px
  on light and dark surfaces. [SVG version](contact-sheet.svg) embeds the PNGs.
- `generate.go`: reproducible source; requires Go, `rsvg-convert` (librsvg), and
  ImageMagick `magick`. Run `go run generate.go` from this directory
  (`go run generate.go -svg-only` rewrites only the SVG masters, no external tools).
  Edit its geometry/palette before regenerating; regeneration overwrites the SVG
  masters and exports in this directory.

## Verification and integration

Verified dimensions and RGBA channels for all twenty PNGs, transparent outer
pixels, opaque plate centers, exact accent colors, and three sizes in every ICO.
Visually reviewed the contact sheet at native icon sizes on both backgrounds.
Sub-second recognition has not been measured with users; the preview does not
establish Windows Shell, high-contrast, or mixed-DPI behavior. Validate those
when integrating, while retaining accessible tooltip/status labels.

**Runtime:** `fenpod-agent` embeds copies of the five `.ico` files under
`packages/fenpod-agent/internal/tray/icons/` (`go:embed`). After regenerating
here, copy them into that directory (see that folder’s README). Procedural
`drawFenpodIcon` remains a secondary fallback; stock Win32 icons are last resort.
Preserve `Offline > Warn > Waiting > Busy > Idle` and the existing five
`IconKind` values. When converting SVG→BGRA, preserve alpha; do not flatten
against the contact-sheet backgrounds.
