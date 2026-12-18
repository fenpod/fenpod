package tray

import (
	"embed"
)

// Design masters: docs/design/tray-icons/. Refresh copies via icons/README.md.
//
//go:embed icons/idle.ico icons/busy.ico icons/waiting.ico icons/warn.ico icons/offline.ico
var embeddedIconFS embed.FS

func embeddedIconFile(kind IconKind) string {
	switch kind {
	case IconBusy:
		return "icons/busy.ico"
	case IconWaiting:
		return "icons/waiting.ico"
	case IconWarn:
		return "icons/warn.ico"
	case IconOffline:
		return "icons/offline.ico"
	default:
		return "icons/idle.ico"
	}
}

// embeddedIconICO returns the design ICO for kind, or nil if missing/corrupt.
func embeddedIconICO(kind IconKind) []byte {
	b, err := embeddedIconFS.ReadFile(embeddedIconFile(kind))
	if err != nil || len(b) < 6 {
		return nil
	}
	// ICONDIR: reserved=0, type=1 (icon)
	if b[0] != 0 || b[1] != 0 || b[2] != 1 || b[3] != 0 {
		return nil
	}
	return b
}
