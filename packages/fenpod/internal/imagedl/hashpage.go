package imagedl

import (
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
)

var (
	hex64Re    = regexp.MustCompile(`(?i)^[0-9a-f]{64}$`)
	pipeRow    = regexp.MustCompile(`(?m)\|\s*([^|\n]+?)\s*\|\s*([0-9A-Fa-f]{64})\s*\|`)
	htmlRow    = regexp.MustCompile(`(?is)<tr[^>]*>\s*<td[^>]*>\s*([^<]+?)\s*</td>\s*<td[^>]*>\s*([0-9A-Fa-f]{64})\s*</td>`)
	wsCollapse = regexp.MustCompile(`\s+`)
)

func NormalizeHexSHA256(value string) string {
	n := strings.ToLower(strings.TrimSpace(strings.ReplaceAll(value, "-", "")))
	if !hex64Re.MatchString(n) {
		return ""
	}
	return n
}

func HashLocaleForLanguage(language string) string {
	lang := strings.TrimSpace(language)
	switch lang {
	case "English (United States)", "English":
		return "English 64-bit"
	case "English International":
		return "English International 64-bit"
	}
	if strings.Contains(lang, "United States") || lang == "English" {
		return "English 64-bit"
	}
	if strings.Contains(lang, "International") {
		return "English International 64-bit"
	}
	return lang
}

// ParseMicrosoftISOHashTable returns locale_label → sha256 from a Microsoft verify page.
func ParseMicrosoftISOHashTable(html string) map[string]string {
	out := map[string]string{}
	if html == "" {
		return out
	}
	for _, re := range []*regexp.Regexp{pipeRow, htmlRow} {
		for _, m := range re.FindAllStringSubmatch(html, -1) {
			if len(m) < 3 {
				continue
			}
			locale := strings.TrimSpace(wsCollapse.ReplaceAllString(m[1], " "))
			digest := NormalizeHexSHA256(m[2])
			if locale != "" && digest != "" {
				out[locale] = digest
			}
		}
	}
	return out
}

func PickMicrosoftISOSHA256(table map[string]string, hashLocale string) string {
	want := strings.TrimSpace(hashLocale)
	if d, ok := table[want]; ok {
		return d
	}
	lower := strings.ToLower(want)
	for label, digest := range table {
		if strings.ToLower(label) == lower {
			return digest
		}
	}
	return ""
}

// FetchPublishSHA256 scrapes the software-download referer page for the published ISO digest.
func FetchPublishSHA256(referer, language string) (digest, locale string, err error) {
	if strings.TrimSpace(referer) == "" {
		return "", "", fmt.Errorf("referer required for Microsoft SHA-256 scrape")
	}
	client := HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 45 * time.Second}
	}
	req, err := http.NewRequest(http.MethodGet, referer, nil)
	if err != nil {
		return "", "", err
	}
	req.Header.Set("User-Agent", userAgent())
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")
	resp, err := client.Do(req)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return "", "", err
	}
	locale = HashLocaleForLanguage(language)
	table := ParseMicrosoftISOHashTable(string(raw))
	digest = PickMicrosoftISOSHA256(table, locale)
	if digest == "" {
		sample := make([]string, 0, 8)
		for k := range table {
			sample = append(sample, k)
			if len(sample) >= 8 {
				break
			}
		}
		return "", locale, fmt.Errorf(
			"no SHA-256 row for %q on Microsoft page (parsed %d locales; e.g. %s)",
			locale, len(table), strings.Join(sample, ", "),
		)
	}
	return digest, locale, nil
}
