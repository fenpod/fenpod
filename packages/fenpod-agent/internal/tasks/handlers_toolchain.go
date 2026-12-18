package tasks

import (
	"encoding/json"
	"strings"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/catalog"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/recipes"
)

type toolchainInstallPayload struct {
	Recipe   string              `json:"recipe"`
	Progress catalog.ProgressEnv `json:"progress,omitempty"`
}

func handleToolchainInstall(ctx *Context, payload json.RawMessage) (TaskResult, error) {
	var req toolchainInstallPayload
	if err := decodePayload(payload, &req); err != nil {
		return SyncFail(400, err.Error()), nil
	}
	recipe := strings.TrimSpace(req.Recipe)
	if recipe == "" {
		return SyncFail(400, "recipe required"), nil
	}
	if !recipes.IsKnown(recipe) {
		return SyncFail(400, "unknown recipe (Fenpod Pro toolchain extension required): "+recipe), nil
	}
	rep := reporterFromEnv(ctx.ProgressCfg, req.Progress)
	if rep != nil {
		rep.Send("running", "toolchain "+recipe)
	}
	result, err := recipes.Run(ctx.Ctx, recipe)
	if err != nil {
		if rep != nil {
			rep.Send("error", err.Error())
		}
		return SyncFail(1, err.Error()), nil
	}
	if rep != nil {
		rep.Send("ok", "toolchain "+recipe+" complete")
	}
	return SyncOK(result), nil
}
