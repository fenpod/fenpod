package vmscreenshot

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod/internal/qemu/qmp"
)

// Result is a screenshot capture outcome.
type Result struct {
	OK      bool   `json:"ok"`
	PNGPath string `json:"png_path,omitempty"`
	PPMPath string `json:"ppm_path,omitempty"`
	Detail  string `json:"detail,omitempty"`
}

func ScreenshotsDir(vmDir string) string {
	return filepath.Join(vmDir, "screenshots")
}

func LatestPath(vmDir string) string {
	return filepath.Join(ScreenshotsDir(vmDir), "latest.png")
}

// MonitorSocket returns the short-lived QMP socket (prefer control) so the
// long-lived event listener can own qemu-monitor.sock.
func MonitorSocket(vmDir string) string {
	ctl := filepath.Join(vmDir, "qemu-control.sock")
	if st, err := os.Stat(ctl); err == nil && !st.IsDir() {
		return ctl
	}
	return filepath.Join(vmDir, "qemu-monitor.sock")
}

// Capture runs QMP screendump and converts PPM→PNG.
func Capture(vmDir, label string, keepPPM bool, monitorSocket string) Result {
	mon := monitorSocket
	if mon == "" {
		mon = MonitorSocket(vmDir)
	}
	outDir := ScreenshotsDir(vmDir)
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return Result{OK: false, Detail: err.Error()}
	}
	stamp := time.Now().UTC().Format("20060102T150405Z")
	safe := sanitizeLabel(label)
	ppmPath := filepath.Join(outDir, stamp+"-"+safe+".ppm")
	pngPath := filepath.Join(outDir, stamp+"-"+safe+".png")
	absPPM, _ := filepath.Abs(ppmPath)
	res := qmp.Execute(mon, "screendump", map[string]any{"filename": absPPM}, 20*time.Second)
	if !res.OK {
		return Result{OK: false, Detail: res.Error}
	}
	st, err := os.Stat(ppmPath)
	if err != nil || st.Size() == 0 {
		return Result{OK: false, Detail: fmt.Sprintf("screendump did not create %s (display may be blank or unset)", ppmPath)}
	}
	if err := PPMToPNG(ppmPath, pngPath); err != nil {
		return Result{OK: false, PPMPath: ppmPath, Detail: fmt.Sprintf("PPM→PNG failed: %v", err)}
	}
	if !keepPPM {
		_ = os.Remove(ppmPath)
	}
	if raw, err := os.ReadFile(pngPath); err == nil {
		_ = os.WriteFile(LatestPath(vmDir), raw, 0o644)
	}
	return Result{OK: true, PNGPath: pngPath, Detail: filepath.Base(pngPath)}
}

func sanitizeLabel(label string) string {
	label = strings.TrimSpace(label)
	if label == "" {
		return "capture"
	}
	var b strings.Builder
	for _, r := range label {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteByte('-')
		}
		if b.Len() >= 48 {
			break
		}
	}
	if b.Len() == 0 {
		return "capture"
	}
	return b.String()
}
