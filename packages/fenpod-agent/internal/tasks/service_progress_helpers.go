package tasks

import (
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/catalog"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/progress"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/serviceops"
)

func serviceReporter(ctx *Context, env catalog.ProgressEnv) *progress.Reporter {
	rep := reporterFromEnv(ctx.ProgressCfg, env)
	if rep.Enabled() {
		return rep
	}
	if ctx.Reporter != nil && ctx.Reporter.Enabled() {
		return ctx.Reporter
	}
	return rep
}

func serviceProgressCallback(rep *progress.Reporter) serviceops.ProgressFn {
	if rep == nil || !rep.Enabled() {
		return nil
	}
	return func(status, message string) {
		_ = rep.Send(progress.StatusFromProvider(status), message)
	}
}

func taskResultFromOutcome(data any, exitCode int, err error) TaskResult {
	res := SyncOK(data)
	res.ExitCode = exitCode
	if exitCode == catalog.CatalogRebootExit {
		res.OK = true
		if err != nil {
			res.Error = err.Error()
		}
		return res
	}
	if err != nil {
		res.OK = false
		res.Error = err.Error()
	}
	return res
}
