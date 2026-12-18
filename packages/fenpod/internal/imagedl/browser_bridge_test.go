package imagedl

import (
	"errors"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
)

func TestResolvedFromOptionsPicksArch(t *testing.T) {
	opts := []any{
		map[string]any{"Uri": "https://software.download.prss.microsoft.com/dbazure/Win11_25H2_English_x64.iso?t=1", "DownloadType": float64(1)},
		map[string]any{"Uri": "https://software.download.prss.microsoft.com/dbazure/26200.6584.250915-1905.25h2_ge_release_svc_refresh_CLIENT_CONSUMER_a64fre_en-us.iso?t=2", "DownloadType": float64(2)},
	}
	arm := defaultProducts["win11-client-arm64"]
	got, err := ResolvedFromOptions(arm, opts, "abc")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got.URL, "a64fre") || got.BuildMajor != 26200 || got.GuestArch != "arm64" || got.SHA256 != "abc" ||
		got.ProductEditionID != 3324 || !strings.HasSuffix(got.Filename, ".iso") {
		t.Fatalf("%+v", got)
	}
	x64 := defaultProducts["win11-client-x64"]
	x64.BuildMajor = 12345
	got, err = ResolvedFromOptions(x64, opts, "")
	if err != nil || got.Filename != "Win11_25H2_English_x64.iso" || got.BuildMajor != 12345 {
		t.Fatalf("%+v %v", got, err)
	}
	if _, err := ResolvedFromOptions(arm, nil, ""); err == nil || !strings.Contains(err.Error(), "no ISO download link") {
		t.Fatalf("empty: %v", err)
	}
}

func TestBrowserEnvHandling(t *testing.T) {
	for _, k := range []string{"FENPOD_MICROSOFT_DOWNLOAD_NO_BROWSER", "FENPOD_MICROSOFT_DOWNLOAD_BROWSER_FALLBACK",
		"FENPOD_MICROSOFT_DOWNLOAD_USE_BROWSER", "FENPOD_MICROSOFT_DOWNLOAD_HEADLESS"} {
		t.Setenv(k, "")
	}
	if !browserFallbackEnabled() || browserForced() || !browserHeadless() {
		t.Fatal("defaults")
	}
	t.Setenv("FENPOD_MICROSOFT_DOWNLOAD_BROWSER_FALLBACK", "off")
	if browserFallbackEnabled() {
		t.Fatal("fallback=off")
	}
	t.Setenv("FENPOD_MICROSOFT_DOWNLOAD_BROWSER_FALLBACK", "1")
	t.Setenv("FENPOD_MICROSOFT_DOWNLOAD_NO_BROWSER", "yes")
	if browserFallbackEnabled() {
		t.Fatal("no_browser")
	}
	t.Setenv("FENPOD_MICROSOFT_DOWNLOAD_USE_BROWSER", "true")
	if !browserForced() {
		t.Fatal("forced")
	}
	t.Setenv("FENPOD_MICROSOFT_DOWNLOAD_HEADLESS", "0")
	if browserHeadless() {
		t.Fatal("headless=0")
	}
}

func TestIsBotProtectionError(t *testing.T) {
	if isBotProtectionError(nil) || isBotProtectionError(errors.New("HTTP 500")) {
		t.Fatal("false positive")
	}
	if !isBotProtectionError(errors.New("Microsoft download link failed: Sentinel marked")) ||
		!isBotProtectionError(errors.New("returned HTML (bot protection?)")) {
		t.Fatal("false negative")
	}
}

// fallbackHarness makes the headless connector fail with connErr and records browser hook calls.
func fallbackHarness(t *testing.T, connErr error) *int {
	t.Helper()
	for _, k := range []string{"FENPOD_MICROSOFT_DOWNLOAD_NO_BROWSER", "FENPOD_MICROSOFT_DOWNLOAD_BROWSER_FALLBACK",
		"FENPOD_MICROSOFT_DOWNLOAD_USE_BROWSER", "FENPOD_MICROSOFT_DOWNLOAD_NO_FALLBACK"} {
		t.Setenv(k, "")
	}
	origJSON, origBridge := JSONGetFn, BrowserBridgeFn
	t.Cleanup(func() { JSONGetFn, BrowserBridgeFn = origJSON, origBridge })
	JSONGetFn = func(*http.Client, string, string) (map[string]any, error) { return nil, connErr }
	calls := 0
	BrowserBridgeFn = func(imageID, manifestPath string) (ResolvedMicrosoftISO, error) {
		calls++
		if manifestPath != "/m.json" {
			t.Errorf("manifestPath=%q", manifestPath)
		}
		return ResolvedMicrosoftISO{URL: "https://cdn.example/" + imageID + ".iso", Filename: imageID + ".iso"}, nil
	}
	return &calls
}

func TestBrowserFallbackDecision(t *testing.T) {
	t.Run("sentinel triggers browser", func(t *testing.T) {
		calls := fallbackHarness(t, errors.New("Microsoft download link failed: Sentinel"))
		got, err := ResolveMicrosoftISOWithBrowserFallback("win11-client-x64", nil, false, "/m.json")
		if err != nil || *calls != 1 || got.Filename != "win11-client-x64.iso" {
			t.Fatalf("%+v %v calls=%d", got, err, *calls)
		}
	})
	t.Run("other errors do not", func(t *testing.T) {
		calls := fallbackHarness(t, errors.New("Microsoft download API HTTP 500"))
		_, err := ResolveMicrosoftISOWithBrowserFallback("win11-client-x64", nil, false, "/m.json")
		if err == nil || *calls != 0 {
			t.Fatalf("%v calls=%d", err, *calls)
		}
	})
	t.Run("NO_BROWSER disables", func(t *testing.T) {
		calls := fallbackHarness(t, errors.New("bot protection"))
		t.Setenv("FENPOD_MICROSOFT_DOWNLOAD_NO_BROWSER", "1")
		_, err := ResolveMicrosoftISOWithBrowserFallback("win11-client-x64", nil, false, "/m.json")
		if err == nil || *calls != 0 {
			t.Fatalf("%v calls=%d", err, *calls)
		}
	})
	t.Run("BROWSER_FALLBACK=0 disables", func(t *testing.T) {
		calls := fallbackHarness(t, errors.New("bot protection"))
		t.Setenv("FENPOD_MICROSOFT_DOWNLOAD_BROWSER_FALLBACK", "0")
		if _, err := ResolveMicrosoftISOWithBrowserFallback("win11-client-x64", nil, false, "/m.json"); err == nil || *calls != 0 {
			t.Fatalf("%v calls=%d", err, *calls)
		}
	})
	t.Run("USE_BROWSER skips connector", func(t *testing.T) {
		calls := fallbackHarness(t, nil)
		JSONGetFn = func(*http.Client, string, string) (map[string]any, error) {
			t.Error("connector must not be called when browser is forced")
			return nil, errors.New("x")
		}
		t.Setenv("FENPOD_MICROSOFT_DOWNLOAD_USE_BROWSER", "1")
		if _, err := ResolveMicrosoftISOWithBrowserFallback("win11-client-arm64", nil, true, "/m.json"); err != nil || *calls != 1 {
			t.Fatalf("%v calls=%d", err, *calls)
		}
	})
	t.Run("browser failure keeps both errors", func(t *testing.T) {
		calls := fallbackHarness(t, errors.New("Sentinel blocked"))
		BrowserBridgeFn = func(string, string) (ResolvedMicrosoftISO, error) {
			*calls++
			return ResolvedMicrosoftISO{}, errors.New("no chrome")
		}
		_, err := ResolveMicrosoftISOWithBrowserFallback("win11-client-x64", nil, false, "/m.json")
		if err == nil || !strings.Contains(err.Error(), "Sentinel blocked") || !strings.Contains(err.Error(), "browser fallback also failed: no chrome") {
			t.Fatalf("%v", err)
		}
	})
}

func TestResolveViaBrowserGuards(t *testing.T) {
	orig := BrowserBridgeFn
	BrowserBridgeFn = nil
	t.Cleanup(func() { BrowserBridgeFn = orig })

	t.Setenv("FENPOD_MICROSOFT_DOWNLOAD_NO_BROWSER", "1")
	if _, err := ResolveViaBrowser("win11-client-x64", ""); err == nil || !strings.Contains(err.Error(), "disabled") {
		t.Fatalf("%v", err)
	}
	t.Setenv("FENPOD_MICROSOFT_DOWNLOAD_NO_BROWSER", "")

	// Direct-download images have no picker product.
	if _, err := ResolveViaBrowser("ws2025-eval-x64", ""); err == nil || !strings.Contains(err.Error(), "no microsoft_download product") {
		t.Fatalf("%v", err)
	}

	// No browser extension registered: clear error pointing at --manual / --iso.
	RegisterBrowserSupport(nil)
	_, err := ResolveViaBrowser("win11-client-x64", "")
	if err == nil || !strings.Contains(err.Error(), "--manual") || !strings.Contains(err.Error(), "image local use") {
		t.Fatalf("%v", err)
	}
	if HasBrowserSupport() || strings.Contains(InteractiveHint("x"), "--interactive") {
		t.Fatal("Community hint must not offer --interactive without the extension")
	}

	// Unreadable manifest is reported.
	if _, err := ResolveViaBrowser("win11-client-x64", filepath.Join(t.TempDir(), "nope.json")); err == nil {
		t.Fatal("expected manifest error")
	}
}
