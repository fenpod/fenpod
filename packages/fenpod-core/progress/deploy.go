package progress

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// DeployProgressSchema is the host→guest deploy snapshot schema.
const DeployProgressSchema = 1

// Deploy operations published by the host.
const (
	OperationFromScratch = "from-scratch"
	OperationApplyGuest  = "apply-guest"
)

// Deploy task status values.
const (
	TaskStatusRunning = "running"
	TaskStatusWaiting = "waiting"
	TaskStatusOK      = "ok"
	TaskStatusError   = "error"
)

// DeployProgress is the host-owned overall + current-task snapshot written to
// host-to-guest.json for the agent UI and tray.
type DeployProgress struct {
	Schema     int    `json:"schema"`
	RunID      string `json:"run_id"`
	Operation  string `json:"operation"` // from-scratch | apply-guest
	Phase      string `json:"phase"`
	PhaseIndex int    `json:"phase_index"`
	PhaseCount int    `json:"phase_count"`
	OverallPct int    `json:"overall_percent"` // 0-100
	TaskID     string `json:"task_id,omitempty"`
	TaskLabel  string `json:"task_label,omitempty"`
	TaskPct    int    `json:"task_percent"` // 0-100
	TaskStatus string `json:"task_status"`  // running|waiting|ok|error
	Message    string `json:"message"`
	// ElapsedSeconds and ETASeconds are learned from recent phase durations.
	// ETASeconds is 0 when this deploy has no history for the remaining phases.
	ElapsedSeconds int    `json:"elapsed_seconds,omitempty"`
	ETASeconds     int    `json:"eta_seconds,omitempty"`
	UpdatedAt      string `json:"updated_at"`
}

// ParseDeployProgress decodes a host→guest deploy snapshot.
func ParseDeployProgress(raw []byte) (DeployProgress, error) {
	var probe map[string]json.RawMessage
	if err := json.Unmarshal(raw, &probe); err != nil {
		return DeployProgress{}, err
	}
	// Deploy snapshots use overall_percent; legacy Event uses seq.
	if _, ok := probe["overall_percent"]; !ok {
		if _, hasOp := probe["operation"]; !hasOp {
			return DeployProgress{}, fmt.Errorf("not a deploy progress snapshot")
		}
	}
	var dp DeployProgress
	if err := json.Unmarshal(raw, &dp); err != nil {
		return DeployProgress{}, err
	}
	if dp.Schema == 0 {
		dp.Schema = DeployProgressSchema
	}
	return dp, nil
}

// Validate checks required DeployProgress fields.
func (dp DeployProgress) Validate() error {
	if strings.TrimSpace(dp.RunID) == "" {
		return fmt.Errorf("deploy progress run_id is required")
	}
	switch dp.Operation {
	case OperationFromScratch, OperationApplyGuest, "":
		// empty allowed during early publish before SetOperation
	default:
		return fmt.Errorf("invalid deploy operation: %q", dp.Operation)
	}
	switch dp.TaskStatus {
	case TaskStatusRunning, TaskStatusWaiting, TaskStatusOK, TaskStatusError, "":
	default:
		return fmt.Errorf("invalid task_status: %q", dp.TaskStatus)
	}
	if dp.OverallPct < 0 || dp.OverallPct > 100 {
		return fmt.Errorf("overall_percent out of range: %d", dp.OverallPct)
	}
	if dp.TaskPct < 0 || dp.TaskPct > 100 {
		return fmt.Errorf("task_percent out of range: %d", dp.TaskPct)
	}
	return nil
}

// Terminal reports a finished deploy (success or failure). Guests use this to
// drop the tray overlay soon after the host stops serving progress.
func (dp DeployProgress) Terminal() bool {
	switch dp.TaskStatus {
	case TaskStatusOK, TaskStatusError:
		return true
	default:
		return false
	}
}

// Succeeded reports a completed deploy at 100%.
func (dp DeployProgress) Succeeded() bool {
	return dp.TaskStatus == TaskStatusOK && dp.OverallPct >= 100
}

// ClampPct clamps n into 0..100.
func ClampPct(n int) int {
	if n < 0 {
		return 0
	}
	if n > 100 {
		return 100
	}
	return n
}

// NowRFC3339 returns UTC RFC3339 for UpdatedAt.
func NowRFC3339() string {
	return time.Now().UTC().Format(time.RFC3339)
}

// IsDeployProgressJSON reports whether raw looks like a DeployProgress snapshot
// rather than a guest Event (which requires seq).
func IsDeployProgressJSON(raw []byte) bool {
	var probe map[string]json.RawMessage
	if err := json.Unmarshal(raw, &probe); err != nil {
		return false
	}
	if _, ok := probe["overall_percent"]; ok {
		return true
	}
	_, hasOp := probe["operation"]
	_, hasSeq := probe["seq"]
	return hasOp && !hasSeq
}
