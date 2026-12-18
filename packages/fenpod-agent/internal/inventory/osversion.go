package inventory

import (
	"fmt"
	"strconv"
	"strings"
)

// normalizeOSVersion corrects what the CurrentVersion registry key reports.
// Windows 11 keeps ProductName "Windows 10 …" and CurrentVersion "6.3" for
// compatibility; build 22000 and later is Windows 11, and the real version is
// CurrentMajor/MinorVersionNumber (10.0) plus DisplayVersion (e.g. 24H2).
func normalizeOSVersion(caption, legacyVersion, build, displayVersion string, major, minor int, hasMajor bool) (string, string) {
	if n, err := strconv.Atoi(strings.TrimSpace(build)); err == nil && n >= 22000 &&
		strings.HasPrefix(caption, "Windows 10") {
		caption = "Windows 11" + strings.TrimPrefix(caption, "Windows 10")
	}
	version := strings.TrimSpace(legacyVersion)
	if hasMajor {
		version = fmt.Sprintf("%d.%d", major, minor)
	}
	if d := strings.TrimSpace(displayVersion); d != "" {
		version += " (" + d + ")"
	}
	return caption, version
}
