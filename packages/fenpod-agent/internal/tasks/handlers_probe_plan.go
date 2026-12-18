package tasks

import (
	"encoding/json"
	"strings"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/probe"
)

type probePlanPayload struct {
	Plan         probe.Plan        `json:"plan"`
	Components   []string          `json:"components,omitempty"`
	ArtifactBase string            `json:"artifact_base,omitempty"`
	Vars         map[string]string `json:"vars,omitempty"`
}

func handleProbePlan(ctx *Context, payload json.RawMessage) (TaskResult, error) {
	var req probePlanPayload
	if len(payload) == 0 {
		return SyncFail(400, "plan required"), nil
	}
	if err := decodePayload(payload, &req); err != nil {
		return SyncFail(400, err.Error()), nil
	}
	if len(req.Plan.Components) == 0 {
		return SyncFail(400, "plan.components required"), nil
	}
	plan := probe.FilterComponents(req.Plan, req.Components)
	env := probe.Env{
		ArtifactHTTPBase: firstNonEmpty(req.ArtifactBase, ctx.ArtifactHTTPBase),
		Vars:             req.Vars,
	}
	if env.Vars == nil {
		env.Vars = map[string]string{}
	}
	if env.ArtifactHTTPBase != "" {
		env.Vars["artifact_base"] = strings.TrimRight(env.ArtifactHTTPBase, "/")
	}
	result, err := probe.RunPlan(plan, env)
	if err != nil {
		return SyncFail(1, err.Error()), nil
	}
	if !result.OK {
		return TaskResult{Mode: TaskModeSync, OK: false, ExitCode: 1, Data: encodeJSONMust(result)}, nil
	}
	return SyncOK(result), nil
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
