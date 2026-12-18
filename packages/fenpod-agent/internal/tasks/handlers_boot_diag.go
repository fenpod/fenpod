package tasks

import (
	"encoding/json"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/bootdiag"
)

func handleGuestBootDiag(_ *Context, _ json.RawMessage) (TaskResult, error) {
	rep := bootdiag.Collect()
	data := map[string]any{
		"osLastBootAt":    rep.OSLastBootAt,
		"osUptimeSeconds": rep.OSUptimeSeconds,
		"wuDeferred":      rep.WUDeferred,
		"wuStampPath":     rep.WUStampPath,
		"wuStampText":     rep.WUStampText,
		"auOptions":       rep.AUOptions,
		"pendingReboot":   rep.PendingReboot,
		"recentReboots":   rep.RecentReboots,
		"hotFixes":        rep.HotFixes,
	}
	if len(rep.Errors) > 0 {
		data["errors"] = rep.Errors
	}
	return SyncOK(data), nil
}
