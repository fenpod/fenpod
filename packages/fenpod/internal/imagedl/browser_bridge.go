package imagedl

import (
	"fmt"
	"os"
	"strings"
	"sync"
)

// BrowserBridgeFn is injectable for tests; when set it replaces the browser resolver.
var BrowserBridgeFn func(imageID, manifestPath string) (ResolvedMicrosoftISO, error)

// BrowserSupport drives a real browser through the Microsoft download picker when
// the picker API refuses automated requests. It is an optional extension: without
// one, Fenpod uses the direct picker API, a pasted link (--manual) or a local ISO.
type BrowserSupport interface {
	// Resolve completes the picker automatically (headless).
	Resolve(product Product) (ResolvedMicrosoftISO, error)
	// ResolveInteractive shows the picker; the user clicks, the link is captured.
	ResolveInteractive(product Product) (ResolvedMicrosoftISO, error)
	// Close shuts any browser left open (interrupt handling).
	Close()
	// InstallHint tells the user how to make the browser path work.
	InstallHint() string
}

// BrowserInstallHint is the CLI hint shown when the Microsoft picker refuses automation.
func BrowserInstallHint() string {
	if b := registeredBrowser(); b != nil {
		return b.InstallHint()
	}
	return "Microsoft's picker refused the automated request. Paste the link from your own browser: " +
		"fenpod image download <id> --manual, or download the ISO yourself and register it with fenpod image local use <id> --file <name>"
}

var (
	browserMu      sync.RWMutex
	browserSupport BrowserSupport
)

// RegisterBrowserSupport installs a browser extension (nil removes it).
func RegisterBrowserSupport(b BrowserSupport) {
	browserMu.Lock()
	defer browserMu.Unlock()
	browserSupport = b
}

func registeredBrowser() BrowserSupport {
	browserMu.RLock()
	defer browserMu.RUnlock()
	return browserSupport
}

// HasBrowserSupport reports whether a browser extension is registered.
func HasBrowserSupport() bool { return registeredBrowser() != nil }

// CloseInteractiveBrowsers closes a browser left open by the extension, if any.
func CloseInteractiveBrowsers() {
	if b := registeredBrowser(); b != nil {
		b.Close()
	}
}

func errNoBrowserSupport(what string) error {
	return fmt.Errorf("%s needs the browser extension (Fenpod Pro); use --manual to paste the ISO link, or fenpod image local use for an ISO you downloaded", what)
}

func browserFallbackEnabled() bool {
	if envTruthy("FENPOD_MICROSOFT_DOWNLOAD_NO_BROWSER") {
		return false
	}
	return !envFalsy("FENPOD_MICROSOFT_DOWNLOAD_BROWSER_FALLBACK")
}

func browserForced() bool {
	return envTruthy("FENPOD_MICROSOFT_DOWNLOAD_USE_BROWSER")
}

// browserHeadless mirrors FENPOD_MICROSOFT_DOWNLOAD_HEADLESS (default on).
func browserHeadless() bool {
	return !envFalsy("FENPOD_MICROSOFT_DOWNLOAD_HEADLESS")
}

func envFalsy(key string) bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv(key)))
	return v == "0" || v == "false" || v == "no" || v == "off"
}

// isBotProtectionError reports whether a headless connector failure warrants the browser fallback.
func isBotProtectionError(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "sentinel") || strings.Contains(msg, "bot protection")
}

// ResolveViaBrowser resolves a picker ISO URL through the registered browser
// extension. manifestPath may be empty (built-in product defaults).
func ResolveViaBrowser(imageID, manifestPath string) (ResolvedMicrosoftISO, error) {
	return resolveViaBrowser(imageID, nil, manifestPath)
}

func resolveViaBrowser(imageID string, entry map[string]any, manifestPath string) (ResolvedMicrosoftISO, error) {
	if BrowserBridgeFn != nil {
		return BrowserBridgeFn(imageID, manifestPath)
	}
	if envTruthy("FENPOD_MICROSOFT_DOWNLOAD_NO_BROWSER") {
		return ResolvedMicrosoftISO{}, fmt.Errorf("Browser fallback disabled (FENPOD_MICROSOFT_DOWNLOAD_NO_BROWSER=1)")
	}
	product, err := ProductForImage(imageID, entry, manifestPath)
	if err != nil {
		return ResolvedMicrosoftISO{}, fmt.Errorf("browser resolve: %w", err)
	}
	b := registeredBrowser()
	if b == nil {
		return ResolvedMicrosoftISO{}, errNoBrowserSupport("browser resolve")
	}
	resolved, err := b.Resolve(*product)
	if err != nil {
		return ResolvedMicrosoftISO{}, fmt.Errorf("browser resolve: %w", err)
	}
	return resolved, nil
}

// ProductForImage returns the picker product for imageID (manifest entry, else manifestPath, else built-ins).
func ProductForImage(imageID string, entry map[string]any, manifestPath string) (*Product, error) {
	if entry == nil && manifestPath != "" {
		m, err := LoadManifest(manifestPath)
		if err != nil {
			return nil, err
		}
		for _, row := range m.Images {
			if strAny(row, "id") == imageID {
				entry = row
				break
			}
		}
	}
	var block map[string]any
	if entry != nil {
		block, _ = entry["microsoft_download"].(map[string]any)
	}
	product := ProductFromManifest(imageID, block)
	if product == nil {
		return nil, fmt.Errorf("no microsoft_download product for %s", imageID)
	}
	return product, nil
}

// resolveUserGuided runs interactive or manual resolution for imageID (no headless/automated attempt).
func resolveUserGuided(mode ResolveMode, imageID string, entry map[string]any, manifestPath string) (ResolvedMicrosoftISO, error) {
	product, err := ProductForImage(imageID, entry, manifestPath)
	if err != nil {
		return ResolvedMicrosoftISO{}, fmt.Errorf("%s resolve: %w", mode, err)
	}
	if mode == ResolveModeManual {
		return manualResolver(*product)
	}
	return interactiveResolver(*product)
}

// ResolveMicrosoftISOWithBrowserFallback tries the headless connector, then the browser extension (if any).
// With FENPOD_MICROSOFT_DOWNLOAD_INTERACTIVE=1 or FENPOD_MICROSOFT_DOWNLOAD_MANUAL=1 (CLI: --interactive /
// --manual) the user completes the picker instead and no automated request is made.
func ResolveMicrosoftISOWithBrowserFallback(imageID string, entry map[string]any, useFallback bool, manifestPath string) (ResolvedMicrosoftISO, error) {
	if mode := ResolveModeFromEnv(); mode != ResolveModeAuto {
		return resolveUserGuided(mode, imageID, entry, manifestPath)
	}
	if browserForced() {
		return resolveViaBrowser(imageID, entry, manifestPath)
	}
	resolved, err := ResolveMicrosoftISO(imageID, entry, useFallback)
	if err == nil {
		return resolved, nil
	}
	if !browserFallbackEnabled() || !isBotProtectionError(err) || (BrowserBridgeFn == nil && registeredBrowser() == nil) {
		return ResolvedMicrosoftISO{}, err
	}
	viaBrowser, berr := resolveViaBrowser(imageID, entry, manifestPath)
	if berr != nil {
		return ResolvedMicrosoftISO{}, fmt.Errorf("%w\n\nbrowser fallback also failed: %v", err, berr)
	}
	return viaBrowser, nil
}
