//go:build windows

package tray

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	procLookupIconIdFromDirectoryEx = user32.NewProc("LookupIconIdFromDirectoryEx")
	procCreateIconFromResourceEx    = user32.NewProc("CreateIconFromResourceEx")
	procCreateBitmap                = gdi32.NewProc("CreateBitmap")
	procCreateIconIndirect          = user32.NewProc("CreateIconIndirect")
	procDestroyIcon                 = user32.NewProc("DestroyIcon")
)

type iconInfo struct {
	Icon     int32
	XHotspot uint32
	YHotspot uint32
	Mask     windows.Handle
	Color    windows.Handle
}

// buildStateIcons creates Fenpod-branded tray icons (16+32 ICO). On failure it
// falls back to stock system icons so the tray still appears. custom is true
// when the icons must be DestroyIcon'd on exit (never destroy stock LoadIcon handles).
func buildStateIcons() (icons map[IconKind]windows.Handle, custom bool) {
	kinds := []IconKind{IconIdle, IconBusy, IconWaiting, IconWarn, IconOffline}
	out := make(map[IconKind]windows.Handle, len(kinds))
	ok := true
	for _, k := range kinds {
		h := createFenpodIcon(k)
		if h == 0 {
			ok = false
			break
		}
		out[k] = h
	}
	if ok {
		return out, true
	}
	for _, h := range out {
		procDestroyIcon.Call(uintptr(h))
	}
	return map[IconKind]windows.Handle{
		IconIdle:    loadStockIcon(idiInformation),
		IconBusy:    loadStockIcon(idiApplication),
		IconWaiting: loadStockIcon(idiWarning),
		IconWarn:    loadStockIcon(idiWarning),
		IconOffline: loadStockIcon(idiError),
	}, false
}

func destroyStateIcons(icons map[IconKind]windows.Handle) {
	for _, h := range icons {
		if h != 0 {
			procDestroyIcon.Call(uintptr(h))
		}
	}
}

func createFenpodIcon(kind IconKind) windows.Handle {
	// Prefer design ICOs (docs/design/tray-icons → icons/*.ico). Procedural
	// packFenpodICO remains a secondary fallback before stock LoadIcon.
	if ico := embeddedIconICO(kind); len(ico) > 0 {
		if h := iconFromICOBytes(ico); h != 0 {
			return h
		}
	}
	if h := iconFromICOBytes(packFenpodICO(kind, 16, 32)); h != 0 {
		return h
	}
	return createFenpodIconSingle(kind, 32)
}

// iconFromICOBytes inflates the best image in a classic .ico blob.
func iconFromICOBytes(ico []byte) windows.Handle {
	if len(ico) < 6 {
		return 0
	}
	off, _, _ := procLookupIconIdFromDirectoryEx.Call(uintptr(unsafe.Pointer(&ico[0])), 1, 0, 0, 0)
	if off == 0 || int(off) >= len(ico) {
		return 0
	}
	const win3Icon = 0x00030000
	rest := len(ico) - int(off)
	h, _, _ := procCreateIconFromResourceEx.Call(
		uintptr(unsafe.Pointer(&ico[off])),
		uintptr(rest),
		1, // fIcon
		win3Icon,
		0, 0, // let Windows choose
		0,
	)
	return windows.Handle(h)
}

func createFenpodIconSingle(kind IconKind, size int) windows.Handle {
	pixels := drawFenpodIcon(size, kind)
	color, _, _ := procCreateBitmap.Call(uintptr(size), uintptr(size), 1, 32, uintptr(unsafe.Pointer(&pixels[0])))
	if color == 0 {
		return 0
	}
	maskBits := make([]byte, ((size+15)/16)*2*size)
	mask, _, _ := procCreateBitmap.Call(uintptr(size), uintptr(size), 1, 1, uintptr(unsafe.Pointer(&maskBits[0])))
	if mask == 0 {
		procDeleteObject.Call(color)
		return 0
	}
	ii := iconInfo{Icon: 1, Mask: windows.Handle(mask), Color: windows.Handle(color)}
	h, _, _ := procCreateIconIndirect.Call(uintptr(unsafe.Pointer(&ii)))
	procDeleteObject.Call(color)
	procDeleteObject.Call(mask)
	return windows.Handle(h)
}
