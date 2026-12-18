package tray

// IconKind selects which tray glyph to show.
type IconKind int

const (
	IconIdle IconKind = iota
	IconBusy
	IconWaiting
	IconWarn
	IconOffline
)

// IconForView picks the tray icon for a status view.
func IconForView(v View) IconKind {
	switch v.Level {
	case LevelOffline:
		return IconOffline
	case LevelWarn:
		return IconWarn
	case LevelBusy:
		if v.Progress.Waiting {
			return IconWaiting
		}
		return IconBusy
	default:
		return IconIdle
	}
}

// clampPct keeps a percent in [0, 100].
func clampPct(pct int) int {
	if pct < 0 {
		return 0
	}
	if pct > 100 {
		return 100
	}
	return pct
}
