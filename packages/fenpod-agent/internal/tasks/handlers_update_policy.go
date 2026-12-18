package tasks

import (
	"encoding/json"
	"strings"
)

type updatePolicyPayload struct {
	Mode      string `json:"mode"`                 // "defer" or "resume"
	PauseDays int    `json:"pause_days,omitempty"` // defer only; default 35
}

// handleUpdatePolicy pauses or restores automatic Windows Update around a catalog apply
// (replaces defer-/resume-windows-update PowerShell helpers).
func handleUpdatePolicy(_ *Context, payload json.RawMessage) (TaskResult, error) {
	var req updatePolicyPayload
	if err := decodePayload(payload, &req); err != nil {
		return SyncFail(400, err.Error()), nil
	}
	mode := strings.ToLower(strings.TrimSpace(req.Mode))
	if mode != "defer" && mode != "resume" {
		return SyncFail(400, `mode must be "defer" or "resume"`), nil
	}
	if req.PauseDays <= 0 {
		req.PauseDays = 35
	}
	result, err := applyUpdatePolicy(mode, req.PauseDays)
	if err != nil {
		return SyncFail(1, err.Error()), nil
	}
	return SyncOK(result), nil
}
