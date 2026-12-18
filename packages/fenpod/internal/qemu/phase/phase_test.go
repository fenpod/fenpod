package phase

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeTestPNG(t *testing.T, path string, width, height int, pixelFn func(x, y, w, h int) (r, g, b byte)) {
	t.Helper()
	pixels := make([]byte, width*height*3)
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			r, g, b := pixelFn(x, y, width, height)
			i := (y*width + x) * 3
			pixels[i] = r
			pixels[i+1] = g
			pixels[i+2] = b
		}
	}
	if err := WritePNGRGBA(path, RGBImage{Width: width, Height: height, Pixels: pixels}); err != nil {
		t.Fatal(err)
	}
}

func TestResolveBundledWin11ARM64Templates(t *testing.T) {
	set, err := ResolvePhaseTemplateSet("en", "win11-client-arm64")
	if err != nil {
		t.Fatal(err)
	}
	if set == nil {
		t.Fatal("expected template set")
	}
	if set.ImageManifestID != "win11-client-arm64" {
		t.Fatalf("%s", set.ImageManifestID)
	}
	phases := map[string]bool{}
	for _, tmpl := range set.Templates {
		phases[tmpl.Phase] = true
	}
	if !phases["desktop"] || !phases["display_uninitialized"] {
		t.Fatalf("%v", phases)
	}
}

func TestClassifyBlackAsDisplayUninitialized(t *testing.T) {
	png := filepath.Join(t.TempDir(), "black.png")
	writeTestPNG(t, png, 160, 90, func(x, y, w, h int) (byte, byte, byte) { return 0, 0, 0 })
	result := ClassifyPNG(png, "en", "win11-client-arm64")
	if result.Phase != PhaseDisplayUninitialized {
		t.Fatalf("%s %s", result.Phase, result.Method)
	}
	if result.Confidence < 0.75 {
		t.Fatalf("%f", result.Confidence)
	}
}

func TestClassifyDesktopTemplateMatch(t *testing.T) {
	UserTemplatesRootOverride = filepath.Join(t.TempDir(), "empty-user-templates")
	t.Cleanup(func() { UserTemplatesRootOverride = "" })
	png := filepath.Join(t.TempDir(), "desktop.png")
	writeTestPNG(t, png, 160, 90, func(x, y, w, h int) (byte, byte, byte) {
		if y < h-8 {
			return byte(40 + x*80/w), byte(90 + y*60/h), 180
		}
		return 20, 20, 28
	})
	result := ClassifyPNG(png, "en", "win11-client-arm64")
	if result.Phase != PhaseDesktop {
		t.Fatalf("%s %s conf=%f", result.Phase, result.Method, result.Confidence)
	}
	if result.Method != "template" {
		t.Fatalf("%s", result.Method)
	}
	if result.Confidence < 0.75 {
		t.Fatalf("%f", result.Confidence)
	}
}

func TestHandoffPolicyDesktopSuppressesUEFIStall(t *testing.T) {
	policy := HandoffPolicyForPhase(PhaseDesktop)
	if !policy.SuppressUEFIStall || !policy.PreferSoftEject || !policy.SuppressForceCap {
		t.Fatalf("%+v", policy)
	}
	vis := policy.ToHandoffVisual()
	if !vis.PreferSoftEject || !vis.SuppressForceCap {
		t.Fatalf("ToHandoffVisual dropped flags: %+v", vis)
	}
}

func TestHandoffPolicyAutomaticRepairAborts(t *testing.T) {
	policy := HandoffPolicyForPhase(PhaseAutomaticRepair)
	if !policy.AbortSetup {
		t.Fatalf("%+v", policy)
	}
}

func TestClassifyUEFIBootManagerTemplateMatch(t *testing.T) {
	UserTemplatesRootOverride = filepath.Join(t.TempDir(), "empty-user-templates")
	t.Cleanup(func() { UserTemplatesRootOverride = "" })
	set, err := ResolvePhaseTemplateSet("en", "win11-client-arm64")
	if err != nil {
		t.Fatal(err)
	}
	var ref string
	for _, tmpl := range set.Templates {
		if tmpl.Phase == string(PhaseUEFIBootManager) {
			ref = tmpl.Path
			break
		}
	}
	if ref == "" {
		t.Fatal("missing uefi_boot_manager reference")
	}
	result := ClassifyPNG(ref, "en", "win11-client-arm64")
	if result.Phase != PhaseUEFIBootManager {
		t.Fatalf("%s %s conf=%f", result.Phase, result.Method, result.Confidence)
	}
	if result.Confidence < 0.85 {
		t.Fatalf("%f", result.Confidence)
	}
}

func TestHandoffPolicyUEFIPrefersSoftEject(t *testing.T) {
	policy := HandoffPolicyForPhase(PhaseUEFIBootManager)
	if !policy.PreferSoftEject || policy.AbortSetup {
		t.Fatalf("%+v", policy)
	}
}

func TestClassifyWinSetupInstallingHeuristic(t *testing.T) {
	UserTemplatesRootOverride = filepath.Join(t.TempDir(), "empty-user-templates")
	t.Cleanup(func() { UserTemplatesRootOverride = "" })
	png := filepath.Join(t.TempDir(), "installing.png")
	// Solid setup blue with white title/progress chrome in the upper-left.
	writeTestPNG(t, png, 320, 240, func(x, y, w, h int) (byte, byte, byte) {
		if y < h/3 && x < w/2 && (y < 28 || (y > 40 && y < 55 && x < 120) || (y > 70 && y < 90 && x < 40)) {
			return 240, 240, 245
		}
		return 0, 90, 158 // ~#005A9E
	})
	result := ClassifyPNG(png, "en", "win11-client-arm64")
	if result.Phase != PhaseWinSetupInstalling {
		t.Fatalf("%s %s conf=%f", result.Phase, result.Method, result.Confidence)
	}
	if result.Confidence < 0.70 {
		t.Fatalf("%f", result.Confidence)
	}
	policy := HandoffPolicyForPhase(PhaseWinSetupInstalling)
	if !policy.ExtendWait || !policy.SuppressForceCap || policy.AbortSetup {
		t.Fatalf("%+v", policy)
	}
}

func TestClassifyLiveWinSetupScreenshot(t *testing.T) {
	src := "/tmp/fenpod-prove/monitor-latest.png"
	if _, err := os.Stat(src); err != nil {
		t.Skip("no live install screenshot")
	}
	UserTemplatesRootOverride = filepath.Join(t.TempDir(), "empty-user-templates")
	t.Cleanup(func() { UserTemplatesRootOverride = "" })
	result := ClassifyPNG(src, "en", "win11-client-arm64")
	if result.Phase != PhaseWinSetupInstalling {
		t.Fatalf("live shot: %s %s conf=%f", result.Phase, result.Method, result.Confidence)
	}
}

func TestClassifyAutomaticRepairTemplateMatch(t *testing.T) {
	UserTemplatesRootOverride = filepath.Join(t.TempDir(), "empty-user-templates")
	t.Cleanup(func() { UserTemplatesRootOverride = "" })
	set, err := ResolvePhaseTemplateSet("en", "win11-client-arm64")
	if err != nil {
		t.Fatal(err)
	}
	if set == nil {
		t.Fatal("expected template set")
	}
	var ref string
	for _, tmpl := range set.Templates {
		if tmpl.Phase == string(PhaseAutomaticRepair) {
			ref = tmpl.Path
			break
		}
	}
	if ref == "" {
		t.Fatal("missing automatic_repair reference template")
	}
	result := ClassifyPNG(ref, "en", "win11-client-arm64")
	if result.Phase != PhaseAutomaticRepair {
		t.Fatalf("%s %s conf=%f", result.Phase, result.Method, result.Confidence)
	}
	if result.Method != "template" {
		t.Fatalf("%s", result.Method)
	}
	if result.Confidence < 0.85 {
		t.Fatalf("%f", result.Confidence)
	}
}

func TestCaptureReferenceToUserStore(t *testing.T) {
	UserTemplatesRootOverride = filepath.Join(t.TempDir(), "user-templates")
	t.Cleanup(func() { UserTemplatesRootOverride = "" })
	src := filepath.Join(t.TempDir(), "shot.png")
	writeTestPNG(t, src, 32, 18, func(x, y, w, h int) (byte, byte, byte) { return 10, 20, 30 })
	dest, err := CapturePhaseReference(src, "en", "win11-client-arm64", "desktop", "reference.png", true, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dest); err != nil {
		t.Fatal(err)
	}
	if filepath.Base(dest) != "reference.png" {
		t.Fatalf("%s", dest)
	}
	if !strings.Contains(dest, "win11-client-arm64") {
		t.Fatalf("%s", dest)
	}
}

func TestAlphaMaskIgnoresWallpaper(t *testing.T) {
	dir := t.TempDir()
	refRGB := filepath.Join(dir, "ref_full.png")
	writeTestPNG(t, refRGB, 160, 90, func(x, y, w, h int) (byte, byte, byte) {
		if y < h-8 {
			return 40, 120, 200
		}
		return 20, 20, 28
	})
	loaded, err := LoadPNG(refRGB)
	if err != nil {
		t.Fatal(err)
	}
	masked := ApplyOpaqueRegionMask(loaded, [4]float64{0, 0.88, 1, 1})
	ref := filepath.Join(dir, "ref_masked.png")
	if err := WritePNGRGBA(ref, masked); err != nil {
		t.Fatal(err)
	}
	reloaded, err := LoadPNG(ref)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.Alpha == nil {
		t.Fatal("expected alpha")
	}
	shot := filepath.Join(dir, "shot.png")
	writeTestPNG(t, shot, 160, 90, func(x, y, w, h int) (byte, byte, byte) {
		if y < h-8 {
			return 220, 80, 40
		}
		return 20, 20, 28
	})
	shotImg, err := LoadPNG(shot)
	if err != nil {
		t.Fatal(err)
	}
	score := TemplateMatchScore(shotImg, reloaded, 80, nil)
	if score < 0.9 {
		t.Fatalf("%f", score)
	}
	bad := filepath.Join(dir, "bad.png")
	writeTestPNG(t, bad, 160, 90, func(x, y, w, h int) (byte, byte, byte) {
		if y < h-8 {
			return 220, 80, 40
		}
		return 200, 200, 40
	})
	badImg, err := LoadPNG(bad)
	if err != nil {
		t.Fatal(err)
	}
	badScore := TemplateMatchScore(badImg, reloaded, 80, nil)
	if badScore >= 0.75 {
		t.Fatalf("%f", badScore)
	}
}

func TestCaptureReferenceWithMaskRegion(t *testing.T) {
	UserTemplatesRootOverride = filepath.Join(t.TempDir(), "user-templates")
	t.Cleanup(func() { UserTemplatesRootOverride = "" })
	src := filepath.Join(t.TempDir(), "shot.png")
	writeTestPNG(t, src, 64, 36, func(x, y, w, h int) (byte, byte, byte) {
		if y < h-4 {
			return 100, 150, 200
		}
		return 10, 10, 12
	})
	region := [4]float64{0, 0.88, 1, 1}
	dest, err := CapturePhaseReference(src, "en", "win11-client-arm64", "desktop", "reference.png", true, &region)
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadPNG(dest)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Alpha == nil {
		t.Fatal("expected alpha")
	}
	if loaded.Alpha[0] >= 128 {
		t.Fatalf("top-left alpha %d", loaded.Alpha[0])
	}
	if loaded.Alpha[len(loaded.Alpha)-1] < 128 {
		t.Fatalf("bottom alpha %d", loaded.Alpha[len(loaded.Alpha)-1])
	}
}
