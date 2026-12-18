package imagedl

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	msProfileID  = "606624d44113"
	msOrgID      = "y6jn8c31"
	msInstanceID = "3540d1d7-3513-4ec3-b52a-a8617733a58c"
	msConnector  = "https://www.microsoft.com/software-download-connector/api"
	msDefaultUA  = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 " +
		"(KHTML, like Gecko) Chrome/122.0.0.0 Safari/537.36"
)

var (
	downloadTypeArch = map[int]string{0: "x86", 1: "amd64", 2: "arm64"}
	buildMajorRe     = regexp.MustCompile(`(?:^|[_-])(\d{5})(?:[._-]|$)`)
	isoNameRe        = regexp.MustCompile(`(?i)/([^/?]+\.iso)`)
)

// JSONGetFn is injectable for unit tests (connector API).
var JSONGetFn func(client *http.Client, rawURL, referer string) (map[string]any, error)

// SessionWarmFn is injectable; production warms cookies and registers sessionID.
var SessionWarmFn func(client *http.Client, product Product, sessionID string) error

// Product describes how to resolve a temporary Microsoft CDN ISO URL.
type Product struct {
	ImageID          string
	ProductEditionID int
	Referer          string
	GuestArch        string
	ReleaseLabel     string
	BuildMajor       int
	Language         string
	Locale           string
}

// ResolvedMicrosoftISO is a temporary CDN link for a retail Win11 ISO.
type ResolvedMicrosoftISO struct {
	URL              string `json:"url"`
	Filename         string `json:"filename"`
	BuildMajor       int    `json:"build_major,omitempty"`
	ReleaseLabel     string `json:"release_label,omitempty"`
	ProductEditionID int    `json:"product_edition_id,omitempty"`
	GuestArch        string `json:"guest_arch,omitempty"`
	SHA256           string `json:"sha256,omitempty"`
}

var defaultProducts = map[string]Product{
	"win11-client-x64": {
		ImageID: "win11-client-x64", ProductEditionID: 3321,
		Referer:   "https://www.microsoft.com/en-us/software-download/windows11",
		GuestArch: "amd64", ReleaseLabel: "25H2 v2 (26200.x)", BuildMajor: 26200,
		Language: "English (United States)", Locale: "en-US",
	},
	"win11-client-arm64": {
		ImageID: "win11-client-arm64", ProductEditionID: 3324,
		Referer:   "https://www.microsoft.com/en-us/software-download/windows11arm64",
		GuestArch: "arm64", ReleaseLabel: "25H2 v2 (26200.x)", BuildMajor: 26200,
		Language: "English (United States)", Locale: "en-US",
	},
}

var fallbackProducts = map[string]Product{
	"win11-client-x64": {
		ImageID: "win11-client-x64", ProductEditionID: 3113,
		Referer:   "https://www.microsoft.com/en-us/software-download/windows11",
		GuestArch: "amd64", ReleaseLabel: "24H2 (26100.x)", BuildMajor: 26100,
		Language: "English (United States)", Locale: "en-US",
	},
	"win11-client-arm64": {
		ImageID: "win11-client-arm64", ProductEditionID: 3131,
		Referer:   "https://www.microsoft.com/en-us/software-download/windows11arm64",
		GuestArch: "arm64", ReleaseLabel: "24H2 (26100.x)", BuildMajor: 26100,
		Language: "English (United States)", Locale: "en-US",
	},
}

var directDownloadImageIDs = map[string]bool{
	"ws2022-eval-x64": true,
	"ws2025-eval-x64": true,
}

func IsSoftwareDownloadPageURL(raw string) bool {
	u := strings.ToLower(strings.TrimSpace(raw))
	return strings.Contains(u, "microsoft.com/software-download/") && !strings.Contains(u, ".iso")
}

func IsDirectISODownloadURL(raw string) bool {
	u := strings.ToLower(strings.TrimSpace(raw))
	if u == "" {
		return false
	}
	if strings.HasPrefix(u, "https://go.microsoft.com/fwlink") {
		return true
	}
	if strings.Contains(u, ".iso") && !strings.Contains(u, "software-download/") {
		return true
	}
	if strings.Contains(u, "download.prss.microsoft.com") || strings.Contains(u, "software-static.download.prss.microsoft.com") {
		return true
	}
	return false
}

func FilenameFromDownloadURI(uri string) string {
	parsed, err := url.Parse(uri)
	if err == nil {
		base := path.Base(parsed.Path)
		if unesc, e := url.QueryUnescape(base); e == nil {
			base = unesc
		}
		if strings.HasSuffix(strings.ToLower(base), ".iso") {
			return base
		}
	}
	if m := isoNameRe.FindStringSubmatch(uri); len(m) == 2 {
		if unesc, e := url.QueryUnescape(m[1]); e == nil {
			return unesc
		}
		return m[1]
	}
	return "fenpod-download.iso"
}

func ParseWindowsISOBuildMajor(filename string) (int, bool) {
	name := path.Base(filename)
	if m := regexp.MustCompile(`^(\d{5})\.`).FindStringSubmatch(name); len(m) == 2 {
		n, err := strconv.Atoi(m[1])
		return n, err == nil
	}
	if m := buildMajorRe.FindStringSubmatch(name); len(m) == 2 {
		n, err := strconv.Atoi(m[1])
		return n, err == nil
	}
	return 0, false
}

func ProductFromManifest(imageID string, block map[string]any) *Product {
	if directDownloadImageIDs[imageID] {
		return nil
	}
	def, hasDef := defaultProducts[imageID]
	if block == nil {
		if hasDef {
			p := def
			return &p
		}
		return nil
	}
	peidRaw, ok := block["product_edition_id"]
	if !ok || peidRaw == nil {
		if hasDef {
			p := def
			return &p
		}
		return nil
	}
	peid, ok := intFromAny(peidRaw)
	if !ok || peid <= 0 {
		if hasDef {
			p := def
			return &p
		}
		return nil
	}
	p := Product{
		ImageID:          imageID,
		ProductEditionID: peid,
		Language:         "English (United States)",
		Locale:           "en-US",
	}
	if hasDef {
		p.Referer = def.Referer
		p.GuestArch = def.GuestArch
		p.ReleaseLabel = def.ReleaseLabel
		p.BuildMajor = def.BuildMajor
		p.Language = def.Language
		p.Locale = def.Locale
	}
	if s := strAny(block, "referer"); s != "" {
		p.Referer = s
	}
	if s := strAny(block, "guest_arch"); s != "" {
		p.GuestArch = s
	}
	if s := strAny(block, "release_label"); s != "" {
		p.ReleaseLabel = s
	}
	if s := strAny(block, "language"); s != "" {
		p.Language = s
	}
	if s := strAny(block, "locale"); s != "" {
		p.Locale = s
	}
	if n, ok := intFromAny(block["build_major"]); ok {
		p.BuildMajor = n
	}
	return &p
}

func intFromAny(v any) (int, bool) {
	switch n := v.(type) {
	case float64:
		return int(n), true
	case int:
		return n, true
	case int64:
		return int(n), true
	case json.Number:
		i, err := n.Int64()
		return int(i), err == nil
	case string:
		i, err := strconv.Atoi(strings.TrimSpace(n))
		return i, err == nil
	default:
		return 0, false
	}
}

func userAgent() string {
	if v := strings.TrimSpace(os.Getenv("FENPOD_MICROSOFT_DOWNLOAD_UA")); v != "" {
		return v
	}
	return msDefaultUA
}

func msTimeout() time.Duration {
	raw := strings.TrimSpace(os.Getenv("FENPOD_MICROSOFT_DOWNLOAD_TIMEOUT_SEC"))
	if raw == "" {
		return 45 * time.Second
	}
	sec, err := strconv.ParseFloat(raw, 64)
	if err != nil || sec < 10 {
		return 45 * time.Second
	}
	return time.Duration(sec * float64(time.Second))
}

// CDNHeaders returns browser-like headers for Microsoft CDN / fwlink fetches.
func CDNHeaders(referer string) map[string]string {
	h := map[string]string{
		"User-Agent":      userAgent(),
		"Accept":          "*/*",
		"Accept-Language": "en-US,en;q=0.9",
	}
	if referer != "" {
		h["Referer"] = referer
	}
	return h
}

func newMSClient() (*http.Client, error) {
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, err
	}
	return &http.Client{
		Timeout: msTimeout(),
		Jar:     jar,
	}, nil
}

func defaultJSONGet(client *http.Client, rawURL, referer string) (map[string]any, error) {
	req, err := http.NewRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent())
	req.Header.Set("Referer", referer)
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("Microsoft download API failed: %w", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("Microsoft download API HTTP %d: %s", resp.StatusCode, truncate(string(raw), 400))
	}
	return parseMSJSON(raw)
}

func parseMSJSON(raw []byte) (map[string]any, error) {
	text := strings.TrimSpace(string(raw))
	if strings.HasPrefix(text, "<") {
		return nil, fmt.Errorf("Microsoft download API returned HTML (bot protection?) — download manually via fenpod image guide or retry later")
	}
	var parsed any
	if err := json.Unmarshal([]byte(text), &parsed); err != nil {
		return nil, fmt.Errorf("Microsoft download API returned non-JSON: %q", truncate(text, 200))
	}
	if s, ok := parsed.(string); ok {
		if err := json.Unmarshal([]byte(s), &parsed); err != nil {
			return nil, fmt.Errorf("Microsoft download API returned nested JSON string: %q", truncate(s, 200))
		}
	}
	m, ok := parsed.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("Microsoft download API returned unexpected JSON type %T", parsed)
	}
	return m, nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

func defaultSessionWarm(client *http.Client, product Product, sessionID string) error {
	if product.Referer == "" {
		return nil
	}
	req, err := http.NewRequest(http.MethodGet, product.Referer, nil)
	if err != nil {
		return nil
	}
	req.Header.Set("User-Agent", userAgent())
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")
	resp, err := client.Do(req)
	if err != nil {
		return nil // best-effort warm
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))

	tagURL := fmt.Sprintf("https://vlscppe.microsoft.com/tags?org_id=%s&session_id=%s", msOrgID, sessionID)
	req2, err := http.NewRequest(http.MethodGet, tagURL, nil)
	if err != nil {
		return fmt.Errorf("session id: %w", err)
	}
	req2.Header.Set("User-Agent", userAgent())
	req2.Header.Set("Referer", product.Referer)
	resp2, err := client.Do(req2)
	if err != nil {
		return fmt.Errorf("Microsoft session registration failed: %w", err)
	}
	defer resp2.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp2.Body, 1<<20))
	// Anti-bot handshake is best-effort (failures ignored in Python).
	_ = ovDFHandshake(client, sessionID, product.Referer)
	return nil
}

func ovDFHandshake(client *http.Client, sessionID, referer string) error {
	mdtURL := fmt.Sprintf(
		"https://ov-df.microsoft.com/mdt.js?instanceId=%s&PageId=si&session_id=%s",
		msInstanceID, sessionID,
	)
	req, err := http.NewRequest(http.MethodGet, mdtURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", userAgent())
	req.Header.Set("Referer", referer)
	resp, err := client.Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	wMatch := regexp.MustCompile(`[?&]w=([A-F0-9]+)`).FindSubmatch(body)
	rtMatch := regexp.MustCompile(`rticks="\+?(\d+)`).FindSubmatch(body)
	if wMatch == nil || rtMatch == nil {
		return nil
	}
	reply := fmt.Sprintf(
		"https://ov-df.microsoft.com/?session_id=%s&CustomerId=%s&PageId=si&w=%s&mdt=%d&rticks=%s",
		sessionID, msInstanceID, wMatch[1], time.Now().UnixMilli(), rtMatch[1],
	)
	req2, err := http.NewRequest(http.MethodGet, reply, nil)
	if err != nil {
		return nil
	}
	req2.Header.Set("User-Agent", userAgent())
	req2.Header.Set("Referer", referer)
	resp2, err := client.Do(req2)
	if err != nil {
		return nil
	}
	defer resp2.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp2.Body, 1<<20))
	return nil
}

func jsonGet(client *http.Client, rawURL, referer string) (map[string]any, error) {
	fn := JSONGetFn
	if fn == nil {
		fn = defaultJSONGet
	}
	return fn(client, rawURL, referer)
}

func resolveWithProduct(client *http.Client, product Product, sessionID string) (ResolvedMicrosoftISO, error) {
	if sessionID == "" {
		sessionID = newSessionID()
	}
	// When JSONGetFn is injected (unit tests), skip live session warm.
	if JSONGetFn == nil {
		warm := SessionWarmFn
		if warm == nil {
			warm = defaultSessionWarm
		}
		if err := warm(client, product, sessionID); err != nil {
			return ResolvedMicrosoftISO{}, err
		}
	}
	skuURL := skuInfoURL(msConnector, product, sessionID)
	skuData, err := jsonGet(client, skuURL, product.Referer)
	if err != nil {
		return ResolvedMicrosoftISO{}, err
	}
	if err := msAPIErrors(skuData, "SKU list"); err != nil {
		return ResolvedMicrosoftISO{}, err
	}
	skus, _ := skuData["Skus"].([]any)
	skuID, err := pickSKUID(skus, product.Language)
	if err != nil {
		return ResolvedMicrosoftISO{}, err
	}
	linkURL := downloadLinksURL(msConnector, product, skuID, sessionID)
	linkData, err := jsonGet(client, linkURL, product.Referer)
	if err != nil {
		return ResolvedMicrosoftISO{}, err
	}
	if err := msAPIErrors(linkData, "download link"); err != nil {
		return ResolvedMicrosoftISO{}, withSentinelHint(product, err)
	}
	opts, _ := linkData["ProductDownloadOptions"].([]any)
	picked, err := pickOption(opts, product.GuestArch)
	if err != nil {
		return ResolvedMicrosoftISO{}, err
	}
	uri, _ := picked["Uri"].(string)
	if uri == "" {
		return ResolvedMicrosoftISO{}, fmt.Errorf("Microsoft returned no ProductDownloadOptions")
	}
	filename := FilenameFromDownloadURI(uri)
	build := product.BuildMajor
	if n, ok := ParseWindowsISOBuildMajor(filename); ok {
		build = n
	}
	return ResolvedMicrosoftISO{
		URL: uri, Filename: filename, BuildMajor: build,
		ReleaseLabel: product.ReleaseLabel, ProductEditionID: product.ProductEditionID,
		GuestArch: product.GuestArch,
	}, nil
}

// skuInfoURL builds the connector URL listing SKUs (languages) for a product edition.
func skuInfoURL(connector string, product Product, sessionID string) string {
	return fmt.Sprintf(
		"%s/getskuinformationbyproductedition?profile=%s&ProductEditionId=%d&SKU=undefined&friendlyFileName=undefined&Locale=%s&sessionID=%s",
		connector, msProfileID, product.ProductEditionID, url.QueryEscape(product.Locale), sessionID,
	)
}

// downloadLinksURL builds the connector URL returning temporary CDN links for a SKU.
func downloadLinksURL(connector string, product Product, skuID, sessionID string) string {
	return fmt.Sprintf(
		"%s/GetProductDownloadLinksBySku?profile=%s&productEditionId=undefined&SKU=%s&friendlyFileName=undefined&Locale=%s&sessionID=%s",
		connector, msProfileID, url.QueryEscape(skuID), url.QueryEscape(product.Locale), sessionID,
	)
}

func msAPIErrors(data map[string]any, label string) error {
	errs, _ := data["Errors"].([]any)
	if len(errs) == 0 {
		return nil
	}
	msg := fmt.Sprint(errs[0])
	if m, ok := errs[0].(map[string]any); ok {
		if v, ok := m["Value"]; ok {
			msg = fmt.Sprint(v)
		}
	}
	return fmt.Errorf("Microsoft %s failed: %s", label, msg)
}

func withSentinelHint(product Product, err error) error {
	if err == nil || !strings.Contains(strings.ToLower(err.Error()), "sentinel") {
		return err
	}
	return fmt.Errorf("%w\n\nMicrosoft bot protection blocked headless API for %s (%s).\n"+
		"Download manually: %s\nThen copy the ISO to iso-drop/ or set WINDOWS_ISO=/absolute/path.\n"+
		"Browser fallback (headless Chrome/Chromium) runs automatically when available; check with: fenpod image install-browser.",
		err, product.ImageID, product.GuestArch, product.Referer)
}

func pickSKUID(skus []any, language string) (string, error) {
	asMaps := make([]map[string]any, 0, len(skus))
	for _, s := range skus {
		if m, ok := s.(map[string]any); ok {
			asMaps = append(asMaps, m)
		}
	}
	for _, sku := range asMaps {
		if sku["Language"] == language {
			if id := fmt.Sprint(sku["Id"]); id != "" && id != "<nil>" {
				return id, nil
			}
		}
	}
	for _, sku := range asMaps {
		lang := fmt.Sprint(sku["Language"])
		loc := fmt.Sprint(sku["LocalizedLanguage"])
		if (strings.Contains(lang, "English") && strings.Contains(lang, "United States")) || loc == "English" {
			if id := fmt.Sprint(sku["Id"]); id != "" && id != "<nil>" {
				return id, nil
			}
		}
	}
	for _, sku := range asMaps {
		if strings.HasPrefix(fmt.Sprint(sku["Language"]), "English") {
			if id := fmt.Sprint(sku["Id"]); id != "" && id != "<nil>" {
				return id, nil
			}
		}
	}
	return "", fmt.Errorf("no SKU for language %q (tried %d language(s))", language, len(asMaps))
}

func archFromOption(option map[string]any) string {
	switch dtype := option["DownloadType"].(type) {
	case float64:
		if a, ok := downloadTypeArch[int(dtype)]; ok {
			return a
		}
	case int:
		if a, ok := downloadTypeArch[dtype]; ok {
			return a
		}
	}
	arch := strings.ToLower(fmt.Sprint(option["Architecture"]))
	if arch == "<nil>" {
		arch = strings.ToLower(fmt.Sprint(option["Arch"]))
	}
	switch arch {
	case "arm64", "aarch64":
		return "arm64"
	case "x64", "amd64":
		return "amd64"
	case "x86", "i386":
		return "x86"
	}
	uri := strings.ToLower(fmt.Sprint(option["Uri"]))
	if strings.Contains(uri, "a64fre") || strings.Contains(uri, "arm64") {
		return "arm64"
	}
	if strings.Contains(uri, "x64fre") || strings.Contains(uri, "x64") {
		return "amd64"
	}
	return "unknown"
}

func pickOption(options []any, guestArch string) (map[string]any, error) {
	want := strings.ToLower(guestArch)
	var maps []map[string]any
	for _, o := range options {
		m, ok := o.(map[string]any)
		if !ok || m["Uri"] == nil || fmt.Sprint(m["Uri"]) == "" {
			continue
		}
		maps = append(maps, m)
	}
	for _, opt := range maps {
		if archFromOption(opt) == want {
			return opt, nil
		}
	}
	if len(maps) == 1 {
		return maps[0], nil
	}
	archs := map[string]bool{}
	for _, o := range maps {
		archs[archFromOption(o)] = true
	}
	var list []string
	for a := range archs {
		list = append(list, a)
	}
	return nil, fmt.Errorf("no %s download in Microsoft response (got: %s)", guestArch, strings.Join(list, ", "))
}

// ResolveMicrosoftISO resolves win11-client-* (picker) entries to a temporary CDN URL.
func ResolveMicrosoftISO(imageID string, manifestEntry map[string]any, useFallback bool) (ResolvedMicrosoftISO, error) {
	var block map[string]any
	if manifestEntry != nil {
		if b, ok := manifestEntry["microsoft_download"].(map[string]any); ok {
			block = b
		}
	}
	product := ProductFromManifest(imageID, block)
	if product == nil {
		return ResolvedMicrosoftISO{}, fmt.Errorf(
			"image %q has no Microsoft software-download resolver (direct CDN/fwlink entries skip this path)",
			imageID,
		)
	}
	client, err := newMSClient()
	if err != nil {
		return ResolvedMicrosoftISO{}, err
	}
	resolved, err := resolveWithProduct(client, *product, "")
	if err == nil {
		return resolved, nil
	}
	primary := err
	if !useFallback {
		return ResolvedMicrosoftISO{}, primary
	}
	if envTruthy("FENPOD_MICROSOFT_DOWNLOAD_NO_FALLBACK") {
		return ResolvedMicrosoftISO{}, primary
	}
	fb, ok := fallbackProducts[imageID]
	if !ok || fb.ProductEditionID == product.ProductEditionID {
		return ResolvedMicrosoftISO{}, primary
	}
	client2, err := newMSClient()
	if err != nil {
		return ResolvedMicrosoftISO{}, primary
	}
	resolved, err = resolveWithProduct(client2, fb, "")
	if err != nil {
		return ResolvedMicrosoftISO{}, primary
	}
	return resolved, nil
}

func envTruthy(key string) bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv(key)))
	return v == "1" || v == "true" || v == "yes" || v == "on"
}

func newSessionID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	// UUID v4-ish layout for Microsoft session endpoints.
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	h := hex.EncodeToString(b[:])
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:32]
}

// ResolveDownloadURLForManifestEntry returns a CDN URL when the manifest URL is a
// software-download landing page; nil result means use the manifest URL as-is (fwlink/direct).
func ResolveDownloadURLForManifestEntry(imageID, manifestURL string, entry map[string]any, useFallback bool) (*ResolvedMicrosoftISO, error) {
	if IsDirectISODownloadURL(manifestURL) {
		return nil, nil
	}
	if !IsSoftwareDownloadPageURL(manifestURL) {
		return nil, nil
	}
	resolved, err := ResolveMicrosoftISO(imageID, entry, useFallback)
	if err != nil {
		return nil, err
	}
	return &resolved, nil
}
