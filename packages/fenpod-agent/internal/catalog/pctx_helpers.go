package catalog

import (
	"strings"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/fsutil"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/paths"
)

func (pctx ProviderContext) pathScope() fsutil.PathScope {
	if strings.TrimSpace(pctx.Paths.Workdir) != "" || len(pctx.Paths.ExtraRoots) > 0 {
		return pctx.Paths
	}
	return fsutil.DefaultScope(paths.ProgramDataAgent)
}

func (pctx ProviderContext) resolvedLogPath() string {
	return strings.TrimSpace(pctx.LogPath)
}

func ResolveLogPath(scope fsutil.PathScope, logPath string) (string, error) {
	logPath = strings.TrimSpace(logPath)
	if logPath == "" {
		return "", nil
	}
	return scope.Resolve(logPath)
}

func resolveProviderLog(pctx ProviderContext) (string, error) {
	return ResolveLogPath(pctx.pathScope(), pctx.LogPath)
}
