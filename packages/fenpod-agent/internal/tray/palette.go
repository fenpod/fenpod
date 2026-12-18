package tray

// rgb uses familiar #RRGGBB values; Win32 COLORREF and icon BGRA are converted
// at the boundary so tray and popup cannot drift to different status palettes.
type rgb uint32

func (c rgb) colorRef() uintptr { return uintptr(c&255)<<16 | uintptr(c&0xff00) | uintptr(c>>16) }
func (c rgb) bgra() bgra        { return bgra{B: byte(c), G: byte(c >> 8), R: byte(c >> 16), A: 255} }

func stateAccent(kind IconKind) rgb {
	switch kind {
	case IconBusy:
		return 0x2563EB
	case IconWaiting:
		return 0xF59E0B
	case IconWarn:
		return 0xEA580C
	case IconOffline:
		return 0xEF4444
	default:
		return 0x10B981
	}
}

func stateLabel(kind IconKind) string {
	switch kind {
	case IconBusy:
		return "Deploying"
	case IconWaiting:
		return "Waiting"
	case IconWarn:
		return "Attention"
	case IconOffline:
		return "Offline"
	default:
		return "Ready"
	}
}
