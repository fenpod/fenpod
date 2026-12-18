package imagedl

import (
	"bufio"
	"fmt"
	"io"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod/internal/agentui"
)

// User-guided Microsoft ISO resolution: when Microsoft's bot protection (Sentinel) rejects the
// automated picker flow, a human can complete the picker in a visible browser (interactive) or
// paste the link from their own browser (manual). Both return the same ResolvedMicrosoftISO as
// the automated path, so `fenpod image download` continues unchanged.

// Environment switches (the CLI flags --interactive / --manual set these).
const (
	InteractiveEnv        = "FENPOD_MICROSOFT_DOWNLOAD_INTERACTIVE"
	ManualEnv             = "FENPOD_MICROSOFT_DOWNLOAD_MANUAL"
	InteractiveTimeoutEnv = "FENPOD_MICROSOFT_DOWNLOAD_INTERACTIVE_TIMEOUT_SEC"
)

// ResolveMode selects how a Microsoft picker ISO link is obtained.
type ResolveMode string

const (
	// ResolveModeAuto: headless connector API, then automated (headless) browser fallback.
	ResolveModeAuto ResolveMode = ""
	// ResolveModeInteractive: visible Chrome; the user clicks through the picker, Fenpod only listens.
	ResolveModeInteractive ResolveMode = "interactive"
	// ResolveModeManual: the user's own default browser; the user pastes the link (no automation at all).
	ResolveModeManual ResolveMode = "manual"
)

// ResolveModeFromEnv reads the resolve mode (manual wins when both are set: it is the zero-automation path).
func ResolveModeFromEnv() ResolveMode {
	switch {
	case envTruthy(ManualEnv):
		return ResolveModeManual
	case envTruthy(InteractiveEnv):
		return ResolveModeInteractive
	default:
		return ResolveModeAuto
	}
}

// interactiveTimeout bounds how long Fenpod waits for the user (default 10 min).
func interactiveTimeout() time.Duration {
	raw := strings.TrimSpace(os.Getenv(InteractiveTimeoutEnv))
	if raw == "" {
		return 10 * time.Minute
	}
	sec, err := strconv.ParseFloat(raw, 64)
	if err != nil || sec <= 0 {
		return 10 * time.Minute
	}
	return time.Duration(sec * float64(time.Second))
}

// Injectable resolvers (tests swap them to check mode routing without a browser or terminal).
var (
	interactiveResolver = func(p Product) (ResolvedMicrosoftISO, error) {
		b := registeredBrowser()
		if b == nil {
			return ResolvedMicrosoftISO{}, errNoBrowserSupport("interactive mode")
		}
		return b.ResolveInteractive(p)
	}
	manualResolver = func(p Product) (ResolvedMicrosoftISO, error) {
		return resolveProductManual(p, os.Stdin, os.Stderr, agentui.OpenBrowser, IsTerminal(os.Stdin))
	}
)

// IsTerminal reports whether f is a character device (TTY).
func IsTerminal(f *os.File) bool {
	if f == nil {
		return false
	}
	st, err := f.Stat()
	return err == nil && st.Mode()&os.ModeCharDevice != 0
}

// ShouldSuggestInteractive decides whether to print the --interactive / --manual hint after an
// automated resolve failure: only for bot-protection failures and only on an interactive terminal.
func ShouldSuggestInteractive(err error, stdinTTY, stdoutTTY bool) bool {
	return stdinTTY && stdoutTTY && isBotProtectionError(err)
}

// InteractiveHint is the terminal hint shown when automation was rejected by Microsoft.
func InteractiveHint(imageID string) string {
	if imageID == "" {
		imageID = "<image-id>"
	}
	hint := "Hint: Microsoft's bot protection rejected the automated download. You can complete the picker yourself:\n"
	if registeredBrowser() != nil {
		hint += "  fenpod image download " + imageID + " --interactive   # visible Chrome window; you click, Fenpod captures the link\n"
	}
	return hint +
		"  fenpod image download " + imageID + " --manual        # your own browser; paste the ISO link (no automation)\n" +
		"  fenpod image download " + imageID + " # or download the ISO yourself, then: fenpod image local use <id> --file <name>"
}

// displayAvailable reports whether a GUI browser window can be shown.
// isMicrosoftISOURL reports whether raw is an https Microsoft CDN (download.prss.microsoft.com) .iso link.
func isMicrosoftISOURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || !strings.EqualFold(u.Scheme, "https") {
		return false
	}
	host := strings.ToLower(u.Hostname())
	if host != "download.prss.microsoft.com" && !strings.HasSuffix(host, ".download.prss.microsoft.com") {
		return false
	}
	return strings.HasSuffix(strings.ToLower(u.Path), ".iso")
}

// uriArch infers the guest arch from a CDN link's filename ("" when unknown).
func uriArch(uri string) string {
	name := strings.ToLower(FilenameFromDownloadURI(uri))
	switch {
	case strings.Contains(name, "a64fre") || strings.Contains(name, "arm64"):
		return "arm64"
	case strings.Contains(name, "x64fre") || strings.Contains(name, "x64"):
		return "amd64"
	}
	return ""
}

// linkExpiry reads the expiry Microsoft encodes in the P1 query parameter (unix seconds), if any.
func linkExpiry(raw string) (time.Time, bool) {
	u, err := url.Parse(raw)
	if err != nil {
		return time.Time{}, false
	}
	p1 := u.Query().Get("P1")
	if p1 == "" {
		return time.Time{}, false
	}
	sec, err := strconv.ParseInt(p1, 10, 64)
	if err != nil || sec <= 0 {
		return time.Time{}, false
	}
	return time.Unix(sec, 0), true
}

// ValidateManualISOURL checks a pasted download link: an https download.prss.microsoft.com .iso URL
// for guestArch that has not expired. It returns the cleaned URL.
func ValidateManualISOURL(raw, guestArch string, now time.Time) (string, error) {
	s := strings.TrimSpace(raw)
	s = strings.Trim(s, `"'<>`)
	s = strings.TrimSpace(s)
	if s == "" {
		return "", fmt.Errorf("empty link")
	}
	if !isMicrosoftISOURL(s) {
		return "", fmt.Errorf("not a Microsoft ISO download link (expected https://…download.prss.microsoft.com/….iso?…); " +
			"right-click the Download button and choose \"Copy link address\"")
	}
	if a := uriArch(s); a != "" && guestArch != "" && !strings.EqualFold(a, guestArch) {
		return "", fmt.Errorf("this link is for %s but the image needs %s (use the %s Download button)", a, guestArch, ArchLabel(guestArch))
	}
	if exp, ok := linkExpiry(s); ok && !exp.After(now) {
		return "", fmt.Errorf("this link expired at %s; generate a fresh one on the Microsoft page", exp.Local().Format(time.RFC1123))
	}
	return s, nil
}

// --- manual mode (zero automation) ---

// resolveProductManual opens the product page in the user's default browser and reads the pasted link.
func resolveProductManual(product Product, in io.Reader, out io.Writer, open func(string) error, stdinTTY bool) (ResolvedMicrosoftISO, error) {
	if strings.TrimSpace(product.Referer) == "" {
		return ResolvedMicrosoftISO{}, fmt.Errorf("no software-download page (referer) for %s", product.ImageID)
	}
	if !stdinTTY {
		return ResolvedMicrosoftISO{}, fmt.Errorf("manual mode reads the pasted link from the terminal, but stdin is not a TTY.\n"+
			"Open %s yourself, copy the %s ISO link, then run: fenpod image download --url '<link>' --dest <path.iso>",
			product.Referer, ArchLabel(product.GuestArch))
	}
	opened := open != nil && open(product.Referer) == nil
	if opened {
		fmt.Fprintf(out, "\nOpened %s in your default browser.\n", product.Referer)
	} else {
		fmt.Fprintf(out, "\nOpen this page in any browser (this or another machine): %s\n", product.Referer)
	}
	fmt.Fprintf(out, "In the browser: select the Windows 11 ISO edition, click Confirm, choose the language %q, click Confirm,\n"+
		"then RIGHT-CLICK the \"%s Download\" button and choose \"Copy link address\" (do not let the browser download it).\n"+
		"Microsoft links expire after about 24 hours.\n", product.Language, ArchLabel(product.GuestArch))
	r := bufio.NewReader(in)
	const attempts = 3
	for i := 0; i < attempts; i++ {
		fmt.Fprint(out, "Paste the download link (empty line to abort): ")
		line, err := r.ReadString('\n')
		if strings.TrimSpace(line) == "" {
			if err != nil && err != io.EOF {
				return ResolvedMicrosoftISO{}, fmt.Errorf("read link: %w", err)
			}
			return ResolvedMicrosoftISO{}, fmt.Errorf("manual mode aborted: no link pasted")
		}
		link, verr := ValidateManualISOURL(line, product.GuestArch, time.Now())
		if verr == nil {
			if exp, ok := linkExpiry(link); ok {
				fmt.Fprintf(out, "Link accepted (valid until %s).\n", exp.Local().Format(time.RFC1123))
			} else {
				fmt.Fprintln(out, "Link accepted (Microsoft links expire after about 24 hours).")
			}
			if msg := manualLanguageWarning(link, product); msg != "" {
				fmt.Fprintln(out, msg)
			}
			return ResolvedFromOptions(product, []any{map[string]any{"Uri": link}}, "")
		}
		fmt.Fprintf(out, "  %v\n", verr)
		if err != nil {
			break
		}
	}
	return ResolvedMicrosoftISO{}, fmt.Errorf("manual mode: no valid Microsoft ISO link pasted")
}

// manualLanguageWarning flags a pasted link whose filename does not look like the expected language
// (the pinned/published SHA-256 is per language, so verification would fail after the download).
func manualLanguageWarning(link string, product Product) string {
	fields := strings.Fields(product.Language)
	if len(fields) == 0 {
		return ""
	}
	name := strings.ToLower(FilenameFromDownloadURI(link))
	if strings.Contains(name, strings.ToLower(fields[0])) ||
		(product.Locale != "" && strings.Contains(name, strings.ToLower(product.Locale))) {
		return ""
	}
	return fmt.Sprintf("Warning: %s does not look like the %q ISO this image expects; SHA-256 verification may fail.", FilenameFromDownloadURI(link), product.Language)
}

// --- passive capture (interactive mode), browser-independent so it is unit-testable ---

// ArchLabel is the Microsoft button label for a guest arch.
func ArchLabel(guestArch string) string {
	if strings.EqualFold(guestArch, "arm64") {
		return "Arm64"
	}
	return "64-bit"
}

// ResolvedFromOptions picks the option for product's guest arch and builds the result.
func ResolvedFromOptions(product Product, options []any, sha256 string) (ResolvedMicrosoftISO, error) {
	if len(options) == 0 {
		return ResolvedMicrosoftISO{}, fmt.Errorf("Browser resolver found no ISO download link on Microsoft page")
	}
	picked, err := pickOption(options, product.GuestArch)
	if err != nil {
		return ResolvedMicrosoftISO{}, err
	}
	uri, _ := picked["Uri"].(string)
	filename := FilenameFromDownloadURI(uri)
	build := product.BuildMajor
	if n, ok := ParseWindowsISOBuildMajor(filename); ok {
		build = n
	}
	return ResolvedMicrosoftISO{
		URL: uri, Filename: filename, BuildMajor: build,
		ReleaseLabel: product.ReleaseLabel, ProductEditionID: product.ProductEditionID,
		GuestArch: product.GuestArch, SHA256: sha256,
	}, nil
}
