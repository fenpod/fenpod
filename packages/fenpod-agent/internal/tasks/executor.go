package tasks

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/jobs"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/observability"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/progress"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/taskhistory"
	"strings"
	"time"
)

// Executor runs registered tasks with allow-list enforcement.
type Executor struct {
	registry *Registry
	jobs     *jobs.Manager
	allowed  []string
	progress progress.Config
	workdir  string
	artifact string
}

// ExecutorConfig configures a task executor.
type ExecutorConfig struct {
	Registry         *Registry
	Jobs             *jobs.Manager
	Allowed          []string
	Progress         progress.Config
	Workdir          string
	ArtifactHTTPBase string
}

// NewExecutor creates a task executor.
func NewExecutor(cfg ExecutorConfig) *Executor {
	reg := cfg.Registry
	if reg == nil {
		reg = NewRegistry()
		RegisterAllHandlers(reg)
	}
	return &Executor{
		registry: reg,
		jobs:     cfg.Jobs,
		allowed:  cfg.Allowed,
		progress: cfg.Progress,
		workdir:  cfg.Workdir,
		artifact: cfg.ArtifactHTTPBase,
	}
}

// Run executes a task synchronously or enqueues an async job.
func (e *Executor) Run(ctx context.Context, taskType string, payload json.RawMessage) (TaskResult, error) {
	if !Allowed(taskType, e.allowed) {
		return SyncFail(403, fmt.Sprintf("task not allowed: %s", taskType)), nil
	}
	handler, mode, ok := e.registry.Handler(taskType)
	if !ok {
		return TaskResult{}, taskNotFound(taskType)
	}
	tctx := &Context{
		Ctx:              ctx,
		Jobs:             e.jobs,
		ProgressCfg:      e.progress,
		ArtifactHTTPBase: e.artifact,
		Workdir:          e.workdir,
	}
	if mode == TaskModeAsync {
		return e.runAsync(tctx, taskType, handler, payload)
	}
	end := observability.Default().BeginTask(taskType)
	defer end()
	observability.Default().Annotate(taskSubject(payload))
	result, err := handler(tctx, payload)
	if err == nil {
		e.persistSyncTask(taskType, result)
	}
	return result, err
}

func (e *Executor) runAsync(tctx *Context, taskType string, handler Handler, payload json.RawMessage) (TaskResult, error) {
	if e.jobs == nil {
		return SyncFail(500, "async tasks require job manager"), nil
	}
	raw := append(json.RawMessage(nil), payload...)
	job, err := e.jobs.CreateFunc(taskType, func(ctx context.Context) (int, string, string, string) {
		tctx.Ctx = ctx
		observability.Default().Annotate(taskSubject(raw))
		res, runErr := handler(tctx, raw)
		stdout := ""
		if len(res.Data) > 0 {
			stdout = string(res.Data)
		}
		errMsg := res.Error
		if runErr != nil && errMsg == "" {
			errMsg = runErr.Error()
		}
		code := res.ExitCode
		if res.OK && code == 0 && errMsg == "" {
			return 0, stdout, "", ""
		}
		if code == 0 && !res.OK {
			code = 1
		}
		return code, stdout, "", errMsg
	})
	if err != nil {
		return TaskResult{}, err
	}
	return AsyncJob(job.ID), nil
}

func (e *Executor) persistSyncTask(taskType string, result TaskResult) {
	if strings.TrimSpace(e.workdir) == "" || result.Mode != TaskModeSync {
		return
	}
	status := "complete"
	if !result.OK {
		status = "failed"
	}
	code := result.ExitCode
	if result.OK && code == 0 {
		code = 0
	}
	if !result.OK && code == 0 {
		code = 1
	}
	stdout := ""
	if len(result.Data) > 0 {
		stdout = string(result.Data)
	}
	now := time.Now().UTC()
	taskhistory.Persist(e.workdir, taskhistory.Snapshot{
		JobID:      fmt.Sprintf("sync-%s-%d", sanitizeTaskID(taskType), now.UnixNano()),
		TaskType:   taskType,
		Command:    []string{"sync:" + taskType},
		Status:     status,
		ExitCode:   code,
		Error:      result.Error,
		StartedAt:  now,
		FinishedAt: now,
		Stdout:     stdout,
	})
}

func sanitizeTaskID(taskType string) string {
	out := strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' || r == '.' {
			return r
		}
		return '-'
	}, taskType)
	if out == "" {
		return "task"
	}
	return out
}
