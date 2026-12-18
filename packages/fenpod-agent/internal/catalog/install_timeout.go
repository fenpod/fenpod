package catalog

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	corecatalog "github.com/fenpod/fenpod/packages/fenpod-core/catalog"
)

// DefaultInstallerTimeoutSec bounds hung vendor installers (e.g. ACE AccessDatabaseEngine)
// when install.timeout_seconds is omitted.
const DefaultInstallerTimeoutSec = corecatalog.DefaultInstallerTimeoutSec

// DefaultPackageManagerTimeoutSec bounds one winget, choco or scoop package when
// install.timeout_seconds is omitted.
const DefaultPackageManagerTimeoutSec = corecatalog.DefaultPackageManagerTimeoutSec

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

// withInstallTimeout returns a child context that cancels a hung install step.
// Explicit install.timeout_seconds always applies; otherwise the provider default
// does (see fenpod-core/catalog.DefaultStepTimeoutSec). sec is 0 when the step has
// no limit.
func withInstallTimeout(ctx context.Context, provider string, install InstallSpec) (context.Context, context.CancelFunc, int) {
	sec := intFromInstall(install, "timeout_seconds", 0)
	if sec <= 0 {
		sec = corecatalog.DefaultStepTimeoutSec(provider)
	}
	if sec <= 0 {
		return ctx, func() {}, 0
	}
	stepCtx, cancel := context.WithTimeout(ctx, time.Duration(sec)*time.Second)
	return stepCtx, cancel, sec
}
