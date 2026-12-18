//go:build windows

package setup

import "golang.org/x/sys/windows"

// currentTickMs is milliseconds since boot (GetTickCount64). Resets on reboot.
// x/sys exposes this as an unexported //sys helper; call the proc directly.
func currentTickMs() uint64 {
	r, _, _ := windows.NewLazySystemDLL("kernel32.dll").NewProc("GetTickCount64").Call()
	return uint64(r)
}
