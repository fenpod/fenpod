package catalog

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// DefaultInstallerTimeoutSec bounds hung vendor installers (e.g. ACE AccessDatabaseEngine)
// when install.timeout_seconds is omitted. Long winget/choco/scoop installs stay unbounded
// at the step level (host WaitJob still applies).
const DefaultInstallerTimeoutSec = 1200

func intFromInstall(in InstallSpec, key string, def int) int {
	v, ok := in[key]
	if !ok || v == nil {
		return def
	}
	switch t := v.(type) {
	case int:
		return t
	case int64:
		return int(t)
	case float64:
		return int(t)
	case json.Number:
		n, err := t.Int64()
		if err != nil {
			return def
		}
		return int(n)
	case string:
		n, err := strconv.Atoi(strings.TrimSpace(t))
		if err != nil {
			return def
		}
		return n
	default:
		n, err := strconv.Atoi(strings.TrimSpace(fmt.Sprint(t)))
		if err != nil {
			return def
		}
		return n
	}
}

func providerUsesInstallerTimeout(provider string) bool {
	switch provider {
	case "exe", "msi", "zip", "portable_zip":
		return true
	default:
		return false
	}
}

// withInstallTimeout returns a child context that cancels hung installer processes.
// Explicit install.timeout_seconds always applies; otherwise exe/msi/zip get a default.
func withInstallTimeout(ctx context.Context, provider string, install InstallSpec) (context.Context, context.CancelFunc, int) {
	sec := intFromInstall(install, "timeout_seconds", 0)
	if sec <= 0 {
		if !providerUsesInstallerTimeout(provider) {
			return ctx, func() {}, 0
		}
		sec = DefaultInstallerTimeoutSec
	}
	stepCtx, cancel := context.WithTimeout(ctx, time.Duration(sec)*time.Second)
	return stepCtx, cancel, sec
}
