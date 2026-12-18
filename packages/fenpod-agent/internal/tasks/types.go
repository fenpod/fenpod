package tasks

import (
	"context"
	"encoding/json"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/jobs"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/progress"
)

// TaskMode indicates whether a task returns inline JSON or an async job id.
type TaskMode string

const (
	TaskModeSync  TaskMode = "sync"
	TaskModeAsync TaskMode = "async"
)

// TaskResult is the unified response from task execution.
type TaskResult struct {
	Mode     TaskMode        `json:"mode"`
	OK       bool            `json:"ok"`
	Data     json.RawMessage `json:"data,omitempty"`
	JobID    string          `json:"jobId,omitempty"`
	Error    string          `json:"error,omitempty"`
	ExitCode int             `json:"exitCode,omitempty"`
}

// Handler executes one task type from a JSON payload.
type Handler func(ctx *Context, payload json.RawMessage) (TaskResult, error)

// Context carries shared runtime dependencies for task handlers.
type Context struct {
	Ctx              context.Context
	Jobs             *jobs.Manager
	ProgressCfg      progress.Config
	ArtifactHTTPBase string
	Workdir          string
	Reporter         *progress.Reporter
}

// SyncOK builds a successful sync result with optional JSON data.
func SyncOK(data any) TaskResult {
	raw, _ := json.Marshal(data)
	return TaskResult{Mode: TaskModeSync, OK: true, Data: raw}
}

// SyncFail builds a failed sync result.
func SyncFail(exitCode int, msg string) TaskResult {
	return TaskResult{Mode: TaskModeSync, OK: false, ExitCode: exitCode, Error: msg}
}

// AsyncJob builds an async result referencing a job id.
func AsyncJob(jobID string) TaskResult {
	return TaskResult{Mode: TaskModeAsync, OK: true, JobID: jobID}
}
