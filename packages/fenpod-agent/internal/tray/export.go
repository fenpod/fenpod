package tray

// Helpers shared with richer tray runners (see RegisterRunner).

// CapDetails trims detail lines to what a details panel shows.
func CapDetails(lines []string) []string { return capDetails(lines) }

// Truncate shortens s to max bytes on a rune boundary, with "...".
func Truncate(s string, max int) string { return truncate(s, max) }

// FirstNonEmpty returns the first non-blank value.
func FirstNonEmpty(values ...string) string { return firstNonEmpty(values...) }

// FormatDuration renders seconds as "42s", "3m 05s" or "1h 02m".
func FormatDuration(seconds int) string { return formatDuration(seconds) }

// StateAccent is the accent colour (0xRRGGBB) for an icon state.
func StateAccent(kind IconKind) uint32 { return uint32(stateAccent(kind)) }

// StateLabel is the short label for an icon state.
func StateLabel(kind IconKind) string { return stateLabel(kind) }
