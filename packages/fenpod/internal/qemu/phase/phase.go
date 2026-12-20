package phase

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/fenpod/fenpod/packages/fenpod/internal/qemu/handoff"
)

type InstallPhase string

const (
	PhaseWinPECopying         InstallPhase = "winpe_copying"
	PhaseWinSetupInstalling   InstallPhase = "win_setup_installing" // "Installing Windows 11" progress UI
	PhaseSpecialize           InstallPhase = "specialize"
	PhaseUEFIBootManager      InstallPhase = "uefi_boot_manager"
	PhaseSetupErrorDialog     InstallPhase = "setup_error_dialog"
	PhaseAutomaticRepair      InstallPhase = "automatic_repair"
	PhaseDesktop              InstallPhase = "desktop"
	PhaseDisplayUninitialized InstallPhase = "display_uninitialized"
	PhaseUnknown              InstallPhase = "unknown"
)

type Match struct {
	Phase           InstallPhase
	Confidence      float64
	Method          string
	Locale          string
	ImageManifestID string
	TemplatePath    string
	ScreenshotPath  string
}

func (m Match) LogLine() string {
	tpl := "-"
	if m.TemplatePath != "" {
		tpl = filepath.Base(m.TemplatePath)
	}
	shot := "-"
	if m.ScreenshotPath != "" {
		shot = filepath.Base(m.ScreenshotPath)
	}
	return fmt.Sprintf(
		"visual phase=%s conf=%.2f method=%s locale=%s image=%s template=%s screenshot=%s",
		m.Phase, m.Confidence, m.Method, m.Locale, m.ImageManifestID, tpl, shot,
	)
}

type VisualHandoffPolicy struct {
	SuppressUEFIStall   bool
	SuppressWarmPlateau bool
	SuppressForceCap    bool
	PreferSoftEject     bool
	AbortSetup          bool
	ExtendWait          bool
}

func (p VisualHandoffPolicy) ToHandoffVisual() handoff.VisualPolicy {
	return handoff.VisualPolicy{
		SuppressUEFIStall:   p.SuppressUEFIStall,
		SuppressWarmPlateau: p.SuppressWarmPlateau,
		SuppressForceCap:    p.SuppressForceCap,
		PreferSoftEject:     p.PreferSoftEject,
		AbortSetup:          p.AbortSetup,
		ExtendWait:          p.ExtendWait,
	}
}

func ClassifierEnabled() bool {
	raw := strings.ToLower(strings.TrimSpace(os.Getenv("FENPOD_INSTALL_PHASE_CLASSIFIER")))
	if raw == "0" || raw == "false" || raw == "no" || raw == "off" {
		return false
	}
	return true
}

func HandoffPolicyForPhase(phase InstallPhase) VisualHandoffPolicy {
	switch phase {
	case PhaseDesktop:
		return VisualHandoffPolicy{
			SuppressUEFIStall:   true,
			SuppressWarmPlateau: true,
			SuppressForceCap:    true,
			PreferSoftEject:     true,
		}
	case PhaseSpecialize, PhaseWinPECopying, PhaseWinSetupInstalling:
		return VisualHandoffPolicy{
			SuppressUEFIStall:   true,
			SuppressWarmPlateau: true,
			SuppressForceCap:    true,
			ExtendWait:          true,
		}
	case PhaseSetupErrorDialog, PhaseAutomaticRepair:
		return VisualHandoffPolicy{AbortSetup: true}
	case PhaseUEFIBootManager:
		// Install USB still in boot order — soft-eject + reset, do not abort yet.
		return VisualHandoffPolicy{PreferSoftEject: true}
	case PhaseDisplayUninitialized:
		return VisualHandoffPolicy{
			SuppressUEFIStall:   true,
			SuppressWarmPlateau: true,
			SuppressForceCap:    true,
			ExtendWait:          true,
		}
	default:
		return VisualHandoffPolicy{}
	}
}

func regionBrightFraction(image RGBImage, x0, y0, x1, y1, thr float64) float64 {
	w, h := image.Width, image.Height
	if w <= 0 || h <= 0 {
		return 0
	}
	xa, xb := int(float64(w)*x0), int(float64(w)*x1)
	ya, yb := int(float64(h)*y0), int(float64(h)*y1)
	if xa < 0 {
		xa = 0
	}
	if ya < 0 {
		ya = 0
	}
	if xb > w {
		xb = w
	}
	if yb > h {
		yb = h
	}
	n, bright := 0, 0
	for y := ya; y < yb; y += 2 {
		for x := xa; x < xb; x += 2 {
			i := (y*w + x) * 3
			l := 0.2126*float64(image.Pixels[i]) + 0.7152*float64(image.Pixels[i+1]) + 0.0722*float64(image.Pixels[i+2])
			n++
			if l > thr {
				bright++
			}
		}
	}
	if n == 0 {
		return 0
	}
	return float64(bright) / float64(n)
}

// heuristicTianocore distinguishes TianoCore splash variants when templates miss.
// "Start boot option" keeps the logo mid-screen; a starting Windows lights the lower band, and only the
// words tell Automatic Repair from a normal start.
func heuristicTianocore(image RGBImage) (InstallPhase, float64) {
	mean, std := ImageLuminanceStats(image)
	if mean > 35 || mean < 2 || std < 15 {
		return PhaseUnknown, 0
	}
	card := regionBrightFraction(image, 0.2, 0.25, 0.8, 0.55, 200)
	if card < 0.05 {
		return PhaseUnknown, 0
	}
	lower := regionBrightFraction(image, 0.25, 0.70, 0.75, 0.90, 180)
	midLogoTail := regionBrightFraction(image, 0.25, 0.50, 0.75, 0.70, 180)
	if lower > 0.003 && midLogoTail < 0.01 {
		if showsRepairText(image) {
			return PhaseAutomaticRepair, 0.72
		}
		// Windows is starting: the spinner, or a message such as "Getting devices
		// ready". The firmware's boot manager shows neither.
		return PhaseUnknown, 0.72
	}
	if midLogoTail > 0.01 || regionBrightFraction(image, 0.25, 0.85, 0.75, 0.98, 180) > 0.002 {
		return PhaseUEFIBootManager, 0.72
	}
	return PhaseUnknown, 0
}

// heuristicWinSetupInstalling detects the solid-blue "Installing Windows 11" UI
// (white title/progress text in the upper-left, mostly uniform blue elsewhere).
func heuristicWinSetupInstalling(image RGBImage) (InstallPhase, float64) {
	w, h := image.Width, image.Height
	if w < 40 || h < 40 || len(image.Pixels) < w*h*3 {
		return PhaseUnknown, 0
	}
	var n, blueDom, bright int
	for y := 0; y < h; y += 3 {
		for x := 0; x < w; x += 3 {
			i := (y*w + x) * 3
			r, g, b := float64(image.Pixels[i]), float64(image.Pixels[i+1]), float64(image.Pixels[i+2])
			n++
			if b > 70 && b > r+25 && b > g+15 {
				blueDom++
			}
			l := 0.2126*r + 0.7152*g + 0.0722*b
			if l > 180 {
				bright++
			}
		}
	}
	if n == 0 {
		return PhaseUnknown, 0
	}
	blueFrac := float64(blueDom) / float64(n)
	brightFrac := float64(bright) / float64(n)
	// Mostly blue field with a little white UI chrome (title / % / Cancel).
	if blueFrac < 0.55 || brightFrac < 0.004 || brightFrac > 0.20 {
		return PhaseUnknown, 0
	}
	// White text is concentrated in the upper half on setup screens.
	upperBright := regionBrightFraction(image, 0.02, 0.05, 0.70, 0.45, 180)
	if upperBright < 0.01 {
		return PhaseUnknown, 0
	}
	return PhaseWinSetupInstalling, 0.78
}

func heuristicPhase(image RGBImage) (InstallPhase, float64) {
	mean, std := ImageLuminanceStats(image)
	if mean < 12.0 && std < 8.0 {
		return PhaseDisplayUninitialized, 0.85
	}
	if phase, conf := heuristicWinSetupInstalling(image); conf > 0 {
		return phase, conf
	}
	if phase, conf := heuristicTianocore(image); conf > 0 {
		return phase, conf
	}
	if mean < 45.0 && std < 25.0 {
		return PhaseUEFIBootManager, 0.55
	}
	if mean > 80.0 && std > 35.0 {
		return PhaseDesktop, 0.45
	}
	return PhaseUnknown, 0
}

func matchTemplates(screenshot RGBImage, templateSet *PhaseTemplateSet) *Match {
	bestPhase := PhaseUnknown
	bestScore := 0.0
	bestPath := ""
	bestMin := 0.0
	for _, ref := range templateSet.Templates {
		tmpl, err := LoadPNG(ref.Path)
		if err != nil {
			continue
		}
		// The boot logo makes up most of this screen, so a normal start scores
		// nearly as high as a repair (0.98): the words decide.
		if InstallPhase(ref.Phase) == PhaseAutomaticRepair && !showsRepairText(screenshot) {
			continue
		}
		score := TemplateMatchScore(screenshot, tmpl, templateSet.CompareWidth, ref.Region)
		if score > bestScore {
			bestScore = score
			bestPhase = InstallPhase(ref.Phase)
			bestPath = ref.Path
			bestMin = ref.MinScore
		}
	}
	if bestPath == "" || bestScore < bestMin {
		return nil
	}
	return &Match{
		Phase:           bestPhase,
		Confidence:      bestScore,
		Method:          "template",
		Locale:          templateSet.Locale,
		ImageManifestID: templateSet.ImageManifestID,
		TemplatePath:    bestPath,
	}
}

func ClassifyPNG(pngPath, locale, imageManifestID string) Match {
	loc := strings.ToLower(locale)
	if loc == "" {
		loc = Locale()
	}
	screenshot, err := LoadPNG(pngPath)
	if err != nil {
		return Match{
			Phase:           PhaseUnknown,
			Method:          "load_error:" + err.Error(),
			Locale:          loc,
			ImageManifestID: imageManifestID,
			ScreenshotPath:  pngPath,
		}
	}
	templateSet, err := ResolvePhaseTemplateSet(loc, imageManifestID)
	if err == nil && templateSet != nil {
		if matched := matchTemplates(screenshot, templateSet); matched != nil {
			matched.ScreenshotPath = pngPath
			return *matched
		}
	}
	phase, conf := heuristicPhase(screenshot)
	return Match{
		Phase:           phase,
		Confidence:      conf,
		Method:          "heuristic",
		Locale:          loc,
		ImageManifestID: imageManifestID,
		ScreenshotPath:  pngPath,
	}
}
