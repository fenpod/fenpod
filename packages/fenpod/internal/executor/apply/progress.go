package apply

import (
	"fmt"
	"image"
	_ "image/png"
	"os"
	"strings"
	"sync"
	"time"

	coreprogress "github.com/fenpod/fenpod/packages/fenpod-core/progress"
	"github.com/fenpod/fenpod/packages/fenpod/internal/agent"
	"github.com/fenpod/fenpod/packages/fenpod/internal/deployprogress"
	"github.com/fenpod/fenpod/packages/fenpod/internal/qemu/vminput"
	"github.com/fenpod/fenpod/packages/fenpod/internal/qemu/vmscreenshot"
	"github.com/fenpod/fenpod/packages/fenpod/internal/workloadhints"
)

func applyScreenshotsDisabled() bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv("FENPOD_APPLY_SCREENSHOTS")))
	return v == "0" || v == "false" || v == "no" || v == "off"
}

// wakeGuestDisplay nudges the USB tablet so ramfb is not stuck on a black idle
// frame. Mouse-only (no keys) to avoid dismissing OOBE/install dialogs.
func wakeGuestDisplay(vmDir string) {
	sock := vmscreenshot.MonitorSocket(vmDir)
	if sock == "" {
		return
	}
	_ = vminput.MovePointer(sock, 380, 280, 800, 600)
	_ = vminput.MovePointer(sock, 420, 320, 800, 600)
	time.Sleep(200 * time.Millisecond)
}

func captureApplyScreenshot(vmDir, label string) string {
	if vmDir == "" || applyScreenshotsDisabled() {
		return ""
	}
	wakeGuestDisplay(vmDir)
	res := vmscreenshot.Capture(vmDir, label, false, "")
	if !res.OK {
		fmt.Fprintf(os.Stderr, "apply screenshot %s failed: %s\n", label, res.Detail)
		return ""
	}
	fmt.Fprintf(os.Stderr, "apply screenshot %s -> %s\n", label, res.PNGPath)
	if isNearBlackPNG(res.PNGPath) {
		fmt.Fprintf(os.Stderr, "apply screenshot %s looks blank (ramfb black) — guest may be locked\n", label)
	}
	return res.PNGPath
}

func isNearBlackPNG(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return false
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w == 0 || h == 0 {
		return false
	}
	stepX, stepY := w/32, h/24
	if stepX < 1 {
		stepX = 1
	}
	if stepY < 1 {
		stepY = 1
	}
	var sum, n int64
	for y := b.Min.Y; y < b.Max.Y; y += stepY {
		for x := b.Min.X; x < b.Max.X; x += stepX {
			r, g, bl, _ := img.At(x, y).RGBA()
			// RGBA() returns 16-bit; fold to 8-bit luma-ish mean.
			sum += int64((r>>8 + g>>8 + bl>>8) / 3)
			n++
		}
	}
	if n == 0 {
		return false
	}
	return sum/n < 8
}

// guestStepHistory is the guest file of real step durations.
// Importing it keeps those times on the host after the VM disk is replaced.
const guestStepHistory = `C:\ProgramData\FenpodAgent\state\step-durations.json`

func importGuestStepHistory(c *agent.Client) {
	if c == nil {
		return
	}
	raw, err := c.ReadFile(guestStepHistory)
	if err != nil || strings.TrimSpace(raw) == "" {
		return
	}
	deployprogress.ImportGuestHistory([]byte(raw))
}

// packageWindow is where one guest package sits in the package sequence.
// The bar uses learned durations across that sequence, and this index when none exist yet.
type packageWindow struct {
	done     []string
	pending  []string
	fallback int
}

var packageWindows sync.Map

func rememberPackageWindow(packageID string, index int, ids []string) {
	if packageID == "" || index < 0 || index >= len(ids) {
		return
	}
	done := make([]string, 0, index)
	for _, id := range ids[:index] {
		done = append(done, "package:"+id)
	}
	pending := make([]string, 0, len(ids)-index-1)
	for _, id := range ids[index+1:] {
		pending = append(pending, "package:"+id)
	}
	fallback := 0
	if n := len(ids); n > 0 {
		fallback = index * 100 / n
	}
	packageWindows.Store(packageID, packageWindow{done: done, pending: pending, fallback: fallback})
}

func lookupPackageWindow(packageID string) (packageWindow, bool) {
	v, ok := packageWindows.Load(packageID)
	if !ok {
		return packageWindow{}, false
	}
	w, ok := v.(packageWindow)
	return w, ok
}

// packageTick is how often the host deploy bar picks up the guest log line and ETA.
// Screenshots stay on a one-minute cadence inside the ticker.
const packageTick = 5 * time.Second

func packageProgressTicker(vmDir, packageID string) func(elapsed time.Duration, status string) {
	lastShotMin := -1
	return func(elapsed time.Duration, status string) {
		extra := guestActivityLine(vmDir)
		if pub := deployprogress.Active(); pub != nil {
			pct := 0
			if w, ok := lookupPackageWindow(packageID); ok {
				pct = w.fallback
				if learned, ok := deployprogress.PackagePhasePercent(w.done, "package:"+packageID, elapsed, w.pending); ok {
					pct = learned
				}
			} else if learned, ok := deployprogress.PercentFromHistory("package:"+packageID, elapsed); ok {
				pct = learned
			}
			st := coreprogress.TaskStatusRunning
			if strings.Contains(strings.ToLower(status), "wait") {
				st = coreprogress.TaskStatusWaiting
			}
			msg := fmt.Sprintf("%s elapsed=%s status=%s", packageID, elapsed.Round(time.Second), status)
			if extra != "" {
				msg += " · " + extra
			}
			pub.SetTask(packageID, packageID, pct, st, msg)
		}
		line := fmt.Sprintf("guest package %s elapsed=%s status=%s", packageID, elapsed, status)
		if extra != "" {
			line += " · " + extra
		}
		fmt.Fprintln(os.Stderr, line)
		mins := int(elapsed.Minutes())
		if mins == lastShotMin {
			return
		}
		lastShotMin = mins
		label := fmt.Sprintf("apply-%s-%dm", sanitizeShotLabel(packageID), mins)
		captureApplyScreenshot(vmDir, label)
		// Best-effort live log tails while long packages run.
		if vmDir == "" {
			return
		}
		paths := workloadhints.LiveLogTails(packageID)
		if len(paths) == 0 {
			return
		}
		c, err := agent.ClientForVMDir(vmDir)
		if err != nil {
			return
		}
		for _, p := range paths {
			raw, err := c.ReadFile(p)
			if err != nil || len(raw) == 0 {
				continue
			}
			tail := tailLines(string(raw), 8)
			if strings.TrimSpace(tail) == "" {
				continue
			}
			base := p
			if i := strings.LastIndexAny(p, `/\`); i >= 0 {
				base = p[i+1:]
			}
			fmt.Fprintf(os.Stderr, "%s tail:\n%s\n", base, tail)
		}
	}
}

// guestActivityLine is the installer's latest log line and learned remainder, from /v1/info.
func guestActivityLine(vmDir string) string {
	if vmDir == "" {
		return ""
	}
	c, err := agent.ClientForVMDir(vmDir)
	if err != nil {
		return ""
	}
	info := c.Info(2 * time.Second)
	if info == nil || info.Raw == nil {
		return ""
	}
	act, _ := info.Raw["activity"].(map[string]any)
	inner, _ := act["activity"].(map[string]any)
	if inner == nil {
		return ""
	}
	var parts []string
	if tail, _ := inner["logTail"].(string); strings.TrimSpace(tail) != "" {
		parts = append(parts, truncateOneLine(tail, 160))
	}
	stepKnown, _ := inner["stepRemainingKnown"].(bool)
	planKnown, _ := inner["remainingKnown"].(bool)
	stepSec := jsonSeconds(inner["stepRemainingSec"])
	usualSec := jsonSeconds(inner["stepUsualSec"])
	planSec := jsonSeconds(inner["remainingSec"])
	switch {
	case stepKnown && stepSec == 0 && usualSec > 0:
		parts = append(parts, fmt.Sprintf("this step is past its usual %s", (time.Duration(usualSec)*time.Second).Round(time.Second)))
	case stepKnown:
		parts = append(parts, fmt.Sprintf("this step ~%s left", (time.Duration(stepSec)*time.Second).Round(time.Second)))
	}
	if planKnown && (!stepKnown || absInt(planSec-stepSec) >= 30) {
		parts = append(parts, fmt.Sprintf("plan ~%s left", (time.Duration(planSec)*time.Second).Round(time.Second)))
	}
	return strings.Join(parts, " · ")
}

func jsonSeconds(v any) int {
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	default:
		return 0
	}
}

func absInt(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

func truncateOneLine(s string, max int) string {
	s = strings.TrimSpace(strings.ReplaceAll(s, "\n", " "))
	if len(s) <= max {
		return s
	}
	return s[:max-3] + "..."
}

func sanitizeShotLabel(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return "pkg"
	}
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteByte('-')
		}
		if b.Len() >= 40 {
			break
		}
	}
	if b.Len() == 0 {
		return "pkg"
	}
	return b.String()
}

func tailLines(text string, n int) string {
	if n <= 0 {
		return ""
	}
	rows := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	if len(rows) <= n {
		return strings.TrimSpace(text)
	}
	return strings.TrimSpace(strings.Join(rows[len(rows)-n:], "\n"))
}
