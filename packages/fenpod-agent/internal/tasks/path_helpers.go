package tasks

import (
	"strings"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/catalog"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/fsutil"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/paths"
)

func pathScope(ctx *Context) fsutil.PathScope {
	workdir := strings.TrimSpace(ctx.Workdir)
	if workdir == "" {
		workdir = paths.ProgramDataAgent
	}
	return fsutil.DefaultScope(workdir)
}

func resolveTaskPath(ctx *Context, path string) (string, error) {
	return pathScope(ctx).Resolve(path)
}

func buildProviderContext(ctx *Context, logPath string) (catalog.ProviderContext, error) {
	scope := pathScope(ctx)
	resolvedLog, err := catalog.ResolveLogPath(scope, logPath)
	if err != nil {
		return catalog.ProviderContext{}, err
	}
	return catalog.ProviderContext{
		LogPath:          resolvedLog,
		Paths:            scope,
		ArtifactHTTPBase: ctx.ArtifactHTTPBase,
	}, nil
}
