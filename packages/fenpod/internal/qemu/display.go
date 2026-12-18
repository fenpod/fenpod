package qemu

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod/internal/env"
)

// DisplayArgv returns optional -display … args for the host UI.
//
// Backends:
//
//	macOS  → cocoa (zoom-to-fit when scaled/fit)
//	Linux  → gtk   (zoom-to-fit when scaled/fit); headless when no GUI session
//
// Neither Cocoa nor GTK exposes a true integer scale on the CLI — only
// stretch-to-window. Integer FENPOD_QEMU_ZOOM values enable zoom-to-fit and a
// best-effort post-launch window resize (osascript / xdotool|wmctrl).
//
// Env:
//
//	FENPOD_QEMU_DISPLAY — full -display override (e.g. none, gtk, cocoa,zoom-to-fit=off)
//	FENPOD_QEMU_ZOOM    — default "2" on macOS and on Linux when DISPLAY/WAYLAND_DISPLAY
//	                      is set; default "off" on headless Linux. "1" = 1:1; "fit" =
//	                      zoom-to-fit only; "0"/"off"/"none" = -display none; integer N
//	                      = zoom-to-fit + Nx window resize attempt.
func DisplayArgv() []string {
	if override := strings.TrimSpace(os.Getenv("FENPOD_QEMU_DISPLAY")); override != "" {
		return []string{"-display", override}
	}
	mode := effectiveZoomMode()
	backend := displayBackend()
	switch mode.kind {
	case zoomNone:
		return []string{"-display", "none"}
	case zoomOneToOne:
		if backend == "" {
			return []string{"-display", "none"}
		}
		return []string{"-display", backend}
	default:
		if backend == "" {
			return []string{"-display", "none"}
		}
		return []string{"-display", backend + ",zoom-to-fit=on"}
	}
}

// displayIsGraphical is true when argv will open a host window (not none / omitted).
func displayIsGraphical() bool {
	if override := strings.TrimSpace(os.Getenv("FENPOD_QEMU_DISPLAY")); override != "" {
		return !strings.EqualFold(override, "none") && !strings.HasPrefix(strings.ToLower(override), "none,")
	}
	return effectiveZoomMode().kind != zoomNone
}

type zoomKind int

const (
	zoomFit zoomKind = iota
	zoomOneToOne
	zoomNone
	zoomScale
)

type hostZoom struct {
	kind   zoomKind
	factor int // for zoomScale; 2 = double window size after launch
}

func defaultZoomRaw() string {
	if runtime.GOOS == "darwin" {
		return "2"
	}
	if runtime.GOOS == "linux" && hostCanShowGUI() {
		return "2"
	}
	return "off"
}

func parseZoomMode(raw string) hostZoom {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		raw = defaultZoomRaw()
	}
	switch strings.ToLower(raw) {
	case "0", "off", "none", "false", "no":
		return hostZoom{kind: zoomNone}
	case "1", "1x":
		return hostZoom{kind: zoomOneToOne}
	case "fit", "zoom-to-fit", "stretch":
		return hostZoom{kind: zoomFit}
	}
	n, err := strconv.Atoi(strings.TrimSuffix(strings.ToLower(raw), "x"))
	if err != nil || n < 1 {
		return hostZoom{kind: zoomScale, factor: 2}
	}
	if n == 1 {
		return hostZoom{kind: zoomOneToOne}
	}
	return hostZoom{kind: zoomScale, factor: n}
}

func effectiveZoomMode() hostZoom {
	explicit := strings.TrimSpace(os.Getenv("FENPOD_QEMU_ZOOM"))
	m := parseZoomMode(explicit)
	if m.kind == zoomNone {
		return m
	}
	// No GUI session: refuse to open gtk/cocoa (CI / ssh without X). Explicit
	// FENPOD_QEMU_DISPLAY still wins in DisplayArgv before this path.
	if !hostCanShowGUI() && runtime.GOOS != "darwin" {
		return hostZoom{kind: zoomNone}
	}
	return m
}

func hostCanShowGUI() bool {
	switch runtime.GOOS {
	case "darwin":
		return true
	case "linux":
		return strings.TrimSpace(os.Getenv("DISPLAY")) != "" ||
			strings.TrimSpace(os.Getenv("WAYLAND_DISPLAY")) != ""
	default:
		return false
	}
}

func displayBackend() string {
	switch runtime.GOOS {
	case "darwin":
		return "cocoa"
	case "linux":
		return "gtk"
	default:
		return ""
	}
}

func zoomFactor() int {
	m := effectiveZoomMode()
	if m.kind != zoomScale {
		return 0
	}
	return m.factor
}

// applyHostZoom best-effort resizes the QEMU window by factor after launch.
func applyHostZoom(argv []string) {
	factor := zoomFactor()
	if factor < 2 {
		return
	}
	bin := qemuBinaryBasename(argv)
	switch runtime.GOOS {
	case "darwin":
		go applyCocoaZoom(bin, factor)
	case "linux":
		go applyLinuxZoom(bin, factor)
	}
}

func qemuBinaryBasename(argv []string) string {
	bin := "qemu-system"
	if len(argv) > 0 {
		base := argv[0]
		if i := strings.LastIndex(base, "/"); i >= 0 {
			base = base[i+1:]
		}
		if base != "" {
			bin = base
		}
	}
	return bin
}

func applyCocoaZoom(bin string, factor int) {
	time.Sleep(1500 * time.Millisecond)
	script := fmt.Sprintf(`
tell application "System Events"
  set procs to every process whose name is %q
  if (count of procs) is 0 then
    set procs to every process whose name contains "qemu-system"
  end if
  if (count of procs) is 0 then return
  tell item 1 of procs
    if (count of windows) is 0 then return
    set {w, h} to size of window 1
    if w < 32 or h < 32 then return
    set size of window 1 to {w * %d, h * %d}
  end tell
end tell
`, bin, factor, factor)
	cmd := exec.Command("osascript", "-e", script)
	if out, err := cmd.CombinedOutput(); err != nil && env.Truthy("QEMU_ZOOM_DEBUG") {
		fmt.Fprintf(os.Stderr, "fenpod: cocoa zoom %dx failed: %v (%s)\n", factor, err, strings.TrimSpace(string(out)))
	}
}

func applyLinuxZoom(bin string, factor int) {
	time.Sleep(1500 * time.Millisecond)
	// Prefer xdotool; fall back to wmctrl. Both are optional host tools.
	if path, err := exec.LookPath("xdotool"); err == nil {
		// search --name is substring match on window name (usually includes qemu-system-*).
		script := fmt.Sprintf(`WID=$(%s search --name %q | head -n1); [ -n "$WID" ] || exit 0; eval $(%s getwindowgeometry --shell "$WID"); [ "${WIDTH:-0}" -ge 32 ] || exit 0; %s windowsize "$WID" $((WIDTH*%d)) $((HEIGHT*%d))`,
			path, bin, path, path, factor, factor)
		cmd := exec.Command("sh", "-c", script)
		if out, err := cmd.CombinedOutput(); err != nil && env.Truthy("QEMU_ZOOM_DEBUG") {
			fmt.Fprintf(os.Stderr, "fenpod: gtk zoom %dx (xdotool) failed: %v (%s)\n", factor, err, strings.TrimSpace(string(out)))
		}
		return
	}
	if path, err := exec.LookPath("wmctrl"); err == nil {
		script := fmt.Sprintf(`WID=$(%s -l | awk 'BEGIN{IGNORECASE=1} /%s/ {print $1; exit}'); [ -n "$WID" ] || exit 0; geom=$(%s -lG | awk -v id="$WID" '$1==id {print $5" "$6; exit}'); set -- $geom; [ "${1:-0}" -ge 32 ] || exit 0; %s -i -r "$WID" -e 0,-1,-1,$(($1*%d)),$(($2*%d))`,
			path, bin, path, path, factor, factor)
		cmd := exec.Command("sh", "-c", script)
		if out, err := cmd.CombinedOutput(); err != nil && env.Truthy("QEMU_ZOOM_DEBUG") {
			fmt.Fprintf(os.Stderr, "fenpod: gtk zoom %dx (wmctrl) failed: %v (%s)\n", factor, err, strings.TrimSpace(string(out)))
		}
	}
}
