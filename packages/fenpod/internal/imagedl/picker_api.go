package imagedl

import "time"

// Exported picker primitives for browser extensions (see BrowserSupport).
// They wrap the direct picker client so an extension reuses the same parsing,
// arch selection and validation as the Community download path.

// PickerConnector is the Microsoft software-download connector API base URL.
const PickerConnector = msConnector

// PickerUserAgent is the User-Agent used for picker requests.
func PickerUserAgent() string { return userAgent() }

// PickerTimeout bounds one picker HTTP exchange.
func PickerTimeout() time.Duration { return msTimeout() }

// PickerSessionID returns a fresh picker session id.
func PickerSessionID() string { return newSessionID() }

// PickerSKUInfoURL is the SKU listing URL for product.
func PickerSKUInfoURL(connector string, product Product, sessionID string) string {
	return skuInfoURL(connector, product, sessionID)
}

// PickerDownloadLinksURL is the download-links URL for a SKU.
func PickerDownloadLinksURL(connector string, product Product, skuID, sessionID string) string {
	return downloadLinksURL(connector, product, skuID, sessionID)
}

// ParsePickerJSON decodes a picker API body.
func ParsePickerJSON(raw []byte) (map[string]any, error) { return parseMSJSON(raw) }

// PickerAPIErrors returns the picker's own error payload as an error, if any.
func PickerAPIErrors(data map[string]any, label string) error { return msAPIErrors(data, label) }

// PickSKUID chooses the SKU for language.
func PickSKUID(skus []any, language string) (string, error) { return pickSKUID(skus, language) }

// PickOption chooses the download option for guestArch.
func PickOption(options []any, guestArch string) (map[string]any, error) {
	return pickOption(options, guestArch)
}

// ArchFromOption reads the guest arch of a download option.
func ArchFromOption(option map[string]any) string { return archFromOption(option) }

// IsMicrosoftISOURL reports whether raw is an https Microsoft CDN .iso link.
func IsMicrosoftISOURL(raw string) bool { return isMicrosoftISOURL(raw) }

// IsBotProtectionError reports a picker refusal caused by bot protection.
func IsBotProtectionError(err error) bool { return isBotProtectionError(err) }

// InteractiveTimeout bounds how long a user-guided resolve waits.
func InteractiveTimeout() time.Duration { return interactiveTimeout() }

// BrowserHeadless mirrors FENPOD_MICROSOFT_DOWNLOAD_HEADLESS (default on).
func BrowserHeadless() bool { return browserHeadless() }

// EnvTruthy reports a 1/true/yes/on environment value.
func EnvTruthy(key string) bool { return envTruthy(key) }

// Truncate shortens s to n bytes with an ellipsis.
func Truncate(s string, n int) string { return truncate(s, n) }
