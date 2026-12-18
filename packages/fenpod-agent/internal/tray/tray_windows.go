//go:build windows

package tray

import (
	"fmt"
	"os"
	"runtime"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Win32 constants (winuser.h / shellapi.h).
const (
	wmDestroy   = 0x0002
	wmPaint     = 0x000F
	wmCommand   = 0x0111
	wmTimer     = 0x0113
	wmLButtonUp = 0x0202
	wmRButtonUp = 0x0205
	wmApp       = 0x8000
	wmTrayIcon  = wmApp + 1

	nimAdd        = 0x00000000
	nimModify     = 0x00000001
	nimDelete     = 0x00000002
	nimSetVersion = 0x00000004

	nifMessage = 0x00000001
	nifIcon    = 0x00000002
	nifTip     = 0x00000004
	// With NOTIFYICON_VERSION_4 the standard tooltip is only shown when asked for.
	nifShowTip = 0x00000080

	notifyIconVersion4 = 4

	idiApplication = 32512
	idiWarning     = 32515
	idiError       = 32513
	idiInformation = 32516

	mfString    = 0x00000000
	mfSeparator = 0x00000800
	mfGrayed    = 0x00000001

	tpmRightButton = 0x0002
	tpmNoNotify    = 0x0080
	tpmReturnCmd   = 0x0100

	swHide       = 0
	swShowNormal = 1
	pollTimerID  = 1
	pollMillis   = 2000

	wsPopup         = 0x80000000
	wsExTopmost     = 0x00000008
	wsExToolWindow  = 0x00000080
	wsExNoActivate  = 0x08000000
	swpNoActivate   = 0x0010
	swpShowWindow   = 0x0040
	spiGetWorkArea  = 0x0030
	idcArrow        = 32512
	dtWordBreak     = 0x0010
	dtNoPrefix      = 0x0800
	dtCalcRect      = 0x0400
	bkTransparent   = 1
	fwNormal        = 400
	fwSemiBold      = 600
	popupWidth      = 380
	popupEdgeMargin = 12

	cmdDetails = 1
	cmdOpenUI  = 2
	cmdLogs    = 3
	cmdExit    = 9
)

var (
	user32  = windows.NewLazySystemDLL("user32.dll")
	shell32 = windows.NewLazySystemDLL("shell32.dll")

	procRegisterClassEx  = user32.NewProc("RegisterClassExW")
	procCreateWindowEx   = user32.NewProc("CreateWindowExW")
	procDefWindowProc    = user32.NewProc("DefWindowProcW")
	procGetMessage       = user32.NewProc("GetMessageW")
	procTranslateMessage = user32.NewProc("TranslateMessage")
	procDispatchMessage  = user32.NewProc("DispatchMessageW")
	procPostQuitMessage  = user32.NewProc("PostQuitMessage")
	procSetTimer         = user32.NewProc("SetTimer")
	procLoadIcon         = user32.NewProc("LoadIconW")
	procCreatePopupMenu  = user32.NewProc("CreatePopupMenu")
	procAppendMenu       = user32.NewProc("AppendMenuW")
	procTrackPopupMenu   = user32.NewProc("TrackPopupMenu")
	procDestroyMenu      = user32.NewProc("DestroyMenu")
	procGetCursorPos     = user32.NewProc("GetCursorPos")
	procSetForeground    = user32.NewProc("SetForegroundWindow")
	procPostMessage      = user32.NewProc("PostMessageW")
	procRegisterMessage  = user32.NewProc("RegisterWindowMessageW")
	procLoadCursor       = user32.NewProc("LoadCursorW")
	procSetWindowPos     = user32.NewProc("SetWindowPos")
	procShowWindow       = user32.NewProc("ShowWindow")
	procInvalidateRect   = user32.NewProc("InvalidateRect")
	procKillTimer        = user32.NewProc("KillTimer")
	procGetDC            = user32.NewProc("GetDC")
	procReleaseDC        = user32.NewProc("ReleaseDC")
	procBeginPaint       = user32.NewProc("BeginPaint")
	procEndPaint         = user32.NewProc("EndPaint")
	procFillRect         = user32.NewProc("FillRect")
	procDrawText         = user32.NewProc("DrawTextW")
	procGetClientRect    = user32.NewProc("GetClientRect")
	procSystemParameters = user32.NewProc("SystemParametersInfoW")
	procShellNotifyIcon  = shell32.NewProc("Shell_NotifyIconW")

	gdi32                = windows.NewLazySystemDLL("gdi32.dll")
	procCreateFont       = gdi32.NewProc("CreateFontW")
	procSelectObject     = gdi32.NewProc("SelectObject")
	procSetBkMode        = gdi32.NewProc("SetBkMode")
	procSetTextColor     = gdi32.NewProc("SetTextColor")
	procCreateSolidBrush = gdi32.NewProc("CreateSolidBrush")
	procDeleteObject     = gdi32.NewProc("DeleteObject")
	procShellExecute     = shell32.NewProc("ShellExecuteW")
)

type wndClassEx struct {
	Size       uint32
	Style      uint32
	WndProc    uintptr
	ClsExtra   int32
	WndExtra   int32
	Instance   windows.Handle
	Icon       windows.Handle
	Cursor     windows.Handle
	Background windows.Handle
	MenuName   *uint16
	ClassName  *uint16
	IconSm     windows.Handle
}

type point struct{ X, Y int32 }

type msg struct {
	Hwnd    windows.Handle
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      point
}

// notifyIconData mirrors NOTIFYICONDATAW (Vista+ layout).
type notifyIconData struct {
	Size            uint32
	Wnd             windows.Handle
	ID              uint32
	Flags           uint32
	CallbackMessage uint32
	Icon            windows.Handle
	Tip             [128]uint16
	State           uint32
	StateMask       uint32
	Info            [256]uint16
	Version         uint32
	InfoTitle       [64]uint16
	InfoFlags       uint32
	GuidItem        windows.GUID
	BalloonIcon     windows.Handle
}

// Options configure the tray.
type Options struct {
	StatusURL string // agent /local/status
	UIURL     string // agent status page, opened from the menu
	LogsDir   string // folder opened from the menu
	// WatchPath is the agent binary this tray was copied from. When it changes (agent
	// upgrade) the tray exits so the service can start the new version.
	WatchPath string
}

type app struct {
	opts           Options
	hwnd           windows.Handle
	icons          map[IconKind]windows.Handle
	hidden         bool   // the user hid the icon; stay alive so the service does not restart it
	taskbarCreated uint32 // broadcast by Explorer when the taskbar is (re)created
	watched        os.FileInfo
	ticks          int

	last View
}

var current *app // the window procedure has no user-data pointer wired; one tray per process

// runMinimal shows the status icon (state tooltip + menu) and blocks until the session ends or the agent is upgraded.
// A second instance in the same session exits immediately.
func runMinimal(opts Options) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	mutexName, _ := windows.UTF16PtrFromString(`Local\FenpodAgentTray`)
	mutex, err := windows.CreateMutex(nil, false, mutexName)
	if err == windows.ERROR_ALREADY_EXISTS {
		return nil
	}
	if err != nil {
		return fmt.Errorf("create mutex: %w", err)
	}
	defer windows.CloseHandle(mutex)

	icons, iconsCustom := buildStateIcons()
	a := &app{opts: opts, icons: icons}
	current = a
	if iconsCustom {
		defer destroyStateIcons(a.icons)
	}

	className, _ := windows.UTF16PtrFromString("FenpodAgentTrayWindow")
	var instance windows.Handle
	if err := windows.GetModuleHandleEx(0, nil, &instance); err != nil {
		return fmt.Errorf("module handle: %w", err)
	}
	cursor, _, _ := procLoadCursor.Call(0, idcArrow)
	wc := wndClassEx{WndProc: syscall.NewCallback(wndProc), Instance: instance, ClassName: className, Cursor: windows.Handle(cursor)}
	wc.Size = uint32(unsafe.Sizeof(wc))
	if atom, _, err := procRegisterClassEx.Call(uintptr(unsafe.Pointer(&wc))); atom == 0 {
		return fmt.Errorf("RegisterClassEx: %w", err)
	}
	title, _ := windows.UTF16PtrFromString("Fenpod agent")
	hwnd, _, err := procCreateWindowEx.Call(0, uintptr(unsafe.Pointer(className)), uintptr(unsafe.Pointer(title)),
		0, 0, 0, 0, 0, 0, 0, uintptr(instance), 0)
	if hwnd == 0 {
		return fmt.Errorf("CreateWindowEx: %w", err)
	}
	a.hwnd = windows.Handle(hwnd)
	tbc, _ := windows.UTF16PtrFromString("TaskbarCreated")
	if id, _, _ := procRegisterMessage.Call(uintptr(unsafe.Pointer(tbc))); id != 0 {
		a.taskbarCreated = uint32(id)
	}
	if opts.WatchPath != "" {
		a.watched, _ = os.Stat(opts.WatchPath)
	}

	if err := a.addIcon(); err != nil {
		return err
	}
	defer a.notify(nimDelete, &notifyIconData{})
	a.refresh()
	procSetTimer.Call(hwnd, pollTimerID, pollMillis, 0)

	var m msg
	for {
		r, _, _ := procGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			return nil
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		procDispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
	}
}

func loadStockIcon(id uintptr) windows.Handle {
	h, _, _ := procLoadIcon.Call(0, id)
	return windows.Handle(h)
}

func wndProc(hwnd, message, wparam, lparam uintptr) uintptr {
	a := current
	if a != nil && hwnd == uintptr(a.hwnd) {
		if a.taskbarCreated != 0 && uint32(message) == a.taskbarCreated {
			// Explorer restarted: every icon is gone and must be added again.
			if !a.hidden {
				_ = a.addIcon()
				a.render(a.last)
			}
			return 0
		}
		switch message {
		case wmTimer:
			a.refresh()
			return 0
		case wmTrayIcon:
			// With NOTIFYICON_VERSION_4 the event is in the low word of lparam.
			switch uint32(lparam) & 0xFFFF {
			case wmLButtonUp:
				shellOpen(a.opts.UIURL)
			case wmRButtonUp:
				a.showMenu()
			}
			return 0
		case wmDestroy:
			procPostQuitMessage.Call(0)
			return 0
		}
	}
	r, _, _ := procDefWindowProc.Call(hwnd, message, wparam, lparam)
	return r
}

func (a *app) baseData() notifyIconData {
	d := notifyIconData{Wnd: a.hwnd, ID: 1}
	d.Size = uint32(unsafe.Sizeof(d))
	return d
}

func (a *app) notify(action uintptr, d *notifyIconData) bool {
	if d.Size == 0 {
		*d = a.baseData()
	}
	r, _, _ := procShellNotifyIcon.Call(action, uintptr(unsafe.Pointer(d)))
	return r != 0
}

func setText(dst []uint16, text string) {
	u := windows.StringToUTF16(text)
	if len(u) > len(dst) {
		u = append(u[:len(dst)-1], 0)
	}
	copy(dst, u)
}

func (a *app) addIcon() error {
	d := a.baseData()
	d.Flags = nifMessage | nifIcon | nifTip | nifShowTip
	d.CallbackMessage = wmTrayIcon
	d.Icon = a.icons[IconBusy]
	setText(d.Tip[:], "Fenpod agent")
	if !a.notify(nimAdd, &d) {
		return fmt.Errorf("Shell_NotifyIcon(NIM_ADD) failed (no taskbar in this session?)")
	}
	d.Version = notifyIconVersion4
	a.notify(nimSetVersion, &d)
	return nil
}

// refresh polls the agent, updates the icon and tooltip, and notifies on changes.
func (a *app) refresh() {
	a.ticks++
	if a.ticks%5 == 0 && a.agentBinaryChanged() {
		procPostQuitMessage.Call(0)
		return
	}
	st, err := Fetch(a.opts.StatusURL)
	view := Summarize(st, err)
	a.last = view
	if a.hidden {
		return
	}
	a.render(view)
}

func (a *app) render(view View) {
	d := a.baseData()
	d.Flags = nifIcon | nifTip | nifShowTip
	kind := IconForView(view)
	d.Icon = a.icons[kind]
	if d.Icon == 0 {
		d.Icon = a.icons[IconBusy]
	}
	setText(d.Tip[:], firstNonEmpty(view.Headline, "Fenpod agent"))
	a.notify(nimModify, &d)
}

func (a *app) agentBinaryChanged() bool {
	if a.watched == nil {
		return false
	}
	now, err := os.Stat(a.opts.WatchPath)
	if err != nil {
		return false // mid-replacement; look again on the next round
	}
	return now.Size() != a.watched.Size() || !now.ModTime().Equal(a.watched.ModTime())
}

func (a *app) showMenu() {
	menu, _, _ := procCreatePopupMenu.Call()
	if menu == 0 {
		return
	}
	defer procDestroyMenu.Call(menu)
	add := func(flags, id uintptr, text string) {
		p, _ := windows.UTF16PtrFromString(text)
		procAppendMenu.Call(menu, flags, id, uintptr(unsafe.Pointer(p)))
	}
	add(mfString|mfGrayed, 0, truncate(a.last.Headline, 80))
	add(mfSeparator, 0, "")
	add(mfString, cmdOpenUI, "Open agent status page")
	add(mfString, cmdLogs, "Open logs folder")
	add(mfSeparator, 0, "")
	add(mfString, cmdExit, "Hide until next sign-in")

	var pt point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	// Required so the menu closes when the user clicks elsewhere.
	procSetForeground.Call(uintptr(a.hwnd))
	cmd, _, _ := procTrackPopupMenu.Call(menu, tpmRightButton|tpmNoNotify|tpmReturnCmd,
		uintptr(pt.X), uintptr(pt.Y), 0, uintptr(a.hwnd), 0)
	procPostMessage.Call(uintptr(a.hwnd), 0, 0, 0)

	switch cmd {
	case cmdOpenUI:
		shellOpen(a.opts.UIURL)
	case cmdLogs:
		shellOpen(a.opts.LogsDir)
	case cmdExit:
		a.hidden = true
		a.notify(nimDelete, &notifyIconData{})
	}
}

func shellOpen(target string) {
	if strings.TrimSpace(target) == "" {
		return
	}
	verb, _ := windows.UTF16PtrFromString("open")
	file, _ := windows.UTF16PtrFromString(target)
	procShellExecute.Call(0, uintptr(unsafe.Pointer(verb)), uintptr(unsafe.Pointer(file)), 0, 0, swShowNormal)
}

// Run shows the tray and blocks until the session ends or the agent is upgraded.
// A second instance in the same session exits immediately.
func Run(opts Options) error {
	if r := registeredRunner(); r != nil {
		return r(opts)
	}
	return runMinimal(opts)
}
