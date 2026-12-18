package agent

import (
	"encoding/json"
	"io"
	"net/http"
	"os"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/fsutil"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/paths"
	"strings"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/jobs"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/progress"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/taskhistory"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/tasks"
)

func (s *Server) handleCreateJob(w http.ResponseWriter, r *http.Request) {
	if !s.effectiveRawExecEnabled() {
		writeError(w, http.StatusForbidden, "raw exec disabled")
		return
	}

	var req jobs.CreateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	if strings.TrimSpace(req.WorkDir) != "" {
		scope := fsutil.DefaultScope(s.cfg.Workdir)
		if strings.TrimSpace(s.cfg.Workdir) == "" {
			scope = fsutil.DefaultScope(paths.ProgramDataAgent)
		}
		resolved, err := scope.Resolve(req.WorkDir)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		req.WorkDir = resolved
	}
	hooks := s.jobHooks(req)
	job, err := s.jobs.Create(req, hooks)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, job)
}

func (s *Server) handleGetJob(w http.ResponseWriter, r *http.Request) {
	id := jobIDFromPath(r.URL.Path, "/v1/jobs/")
	if id == "" {
		writeError(w, http.StatusBadRequest, "job id required")
		return
	}
	if job, ok := s.lookupJob(id); ok {
		writeJSON(w, http.StatusOK, job)
		return
	}
	writeError(w, http.StatusNotFound, "not found")
}

func (s *Server) lookupJob(id string) (map[string]any, bool) {
	if job, ok := s.jobs.Get(id); ok {
		return jobSnapshotJSON(job, false), true
	}
	entry, ok := taskhistory.Lookup(s.cfg.Workdir, id)
	if !ok {
		return nil, false
	}
	startedAt := entry.TS
	if entry.StartedAt != "" {
		startedAt = entry.StartedAt
	}
	status := entry.Status
	exitCode := entry.ExitCode
	errMsg := entry.Error
	if taskhistory.IsInFlightStatus(status) {
		status = string(jobs.StatusFailed)
		exitCode = -1
		errMsg = taskhistory.StaleInFlightError
	}
	out := map[string]any{
		"id": id, "status": status, "taskType": entry.TaskType,
		"command": entryCommandJSON(entry), "exitCode": exitCode,
		"error": errMsg, "startedAt": startedAt, "persisted": true,
	}
	if entry.FinishedAt != "" {
		out["finishedAt"] = entry.FinishedAt
	}
	stdoutCaptured := entry.Stdout != ""
	stderrCaptured := entry.Stderr != "" || entry.Error != ""
	out["stdoutCaptured"] = stdoutCaptured
	out["stderrCaptured"] = stderrCaptured
	return out, true
}

func entryCommandJSON(entry taskhistory.Entry) []string {
	if len(entry.Command) > 0 {
		return append([]string(nil), entry.Command...)
	}
	return []string{taskhistory.FormatCommand(entry.TaskType)}
}

func jobSnapshotJSON(job *jobs.Job, persisted bool) map[string]any {
	out := map[string]any{
		"id": job.ID, "status": job.Status, "command": job.Command,
		"startedAt": job.StartedAt, "persisted": persisted,
		"stdoutCaptured": !persisted, "stderrCaptured": !persisted,
	}
	if job.TaskType != "" {
		out["taskType"] = job.TaskType
	}
	if job.ExitCode != nil {
		out["exitCode"] = *job.ExitCode
	}
	if job.Error != "" {
		out["error"] = job.Error
	}
	if !job.FinishedAt.IsZero() {
		out["finishedAt"] = job.FinishedAt
	}
	return out
}

func (s *Server) handleJobStdout(w http.ResponseWriter, r *http.Request) {
	id := jobIDFromPath(strings.TrimSuffix(r.URL.Path, "/stdout"), "/v1/jobs/")
	out, ok := s.jobs.Stdout(id)
	if !ok {
		if entry, hist := taskhistory.Lookup(s.cfg.Workdir, id); hist {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.Header().Set("X-Fenpod-Job-Persisted", "1")
			_, _ = io.WriteString(w, entry.Stdout)
			return
		}
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = io.WriteString(w, out)
}

func (s *Server) handleJobStderr(w http.ResponseWriter, r *http.Request) {
	id := jobIDFromPath(strings.TrimSuffix(r.URL.Path, "/stderr"), "/v1/jobs/")
	out, ok := s.jobs.Stderr(id)
	if !ok {
		if entry, hist := taskhistory.Lookup(s.cfg.Workdir, id); hist {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.Header().Set("X-Fenpod-Job-Persisted", "1")
			if entry.Stderr != "" {
				_, _ = io.WriteString(w, entry.Stderr)
				return
			}
			if entry.Error != "" {
				_, _ = io.WriteString(w, entry.Error)
			}
			return
		}
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = io.WriteString(w, out)
}

func (s *Server) handleCancelJob(w http.ResponseWriter, r *http.Request) {
	id := jobIDFromPath(strings.TrimSuffix(r.URL.Path, "/cancel"), "/v1/jobs/")
	job, err := s.jobs.Cancel(id)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeJSON(w, http.StatusConflict, job)
		return
	}
	writeJSON(w, http.StatusOK, job)
}

func jobIDFromPath(path, prefix string) string {
	return strings.Trim(strings.TrimPrefix(path, prefix), "/")
}

type TaskRequest struct {
	Payload json.RawMessage `json:"payload,omitempty"`
}

func (s *Server) handleTask(w http.ResponseWriter, r *http.Request) {
	taskType := strings.TrimPrefix(r.URL.Path, "/v1/tasks/")
	if taskType == "" {
		writeError(w, http.StatusBadRequest, "task type required")
		return
	}
	var req TaskRequest
	if r.Body != nil {
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid json")
			return
		}
	}
	if s.executor == nil {
		writeError(w, http.StatusInternalServerError, "task executor not configured")
		return
	}
	result, err := s.executor.Run(r.Context(), taskType, req.Payload)
	if err != nil {
		s.log.Warn("task invoke failed", "task", taskType, "error", err.Error())
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.logTaskResult(taskType, result)
	status := http.StatusOK
	if result.Mode == "async" {
		status = http.StatusAccepted
	}
	if !result.OK && result.Mode != "async" {
		status = http.StatusUnprocessableEntity
	}
	writeJSON(w, status, result)
}

// logTaskResult writes coordination lines to agent.log. Job output and lifecycle live in
// task-history.jsonl; catalog/winget detail lives in install-catalog-plan.log; progress
// lines live in progress.log / guest-to-host.jsonl.
func (s *Server) logTaskResult(taskType string, result tasks.TaskResult) {
	switch result.Mode {
	case tasks.TaskModeAsync:
		if result.OK && result.JobID != "" {
			s.log.Info("async task enqueued", "task", taskType, "job_id", result.JobID)
		} else if !result.OK {
			s.log.Warn("async task rejected", "task", taskType, "error", result.Error)
		}
	case tasks.TaskModeSync:
		if !result.OK {
			s.log.Warn("sync task failed", "task", taskType, "exit", result.ExitCode, "error", result.Error)
		} else {
			s.log.Debug("sync task ok", "task", taskType)
		}
	}
}

func (s *Server) jobHooks(req jobs.CreateRequest) *jobs.JobHooks {
	rep := progress.NewReporter(s.progress, req.Env)
	hookProgress := progress.HookProgressEnabled(req)
	return &jobs.JobHooks{
		OnStart: func() {
			if hookProgress && rep.Enabled() {
				_ = rep.Send(progress.StatusRunning, "job started")
			}
		},
		OnStdoutLine: func(line string) {
			if hookProgress {
				rep.HandleStdoutLine(line)
			}
		},
		OnFinish: func(status jobs.Status, exitCode int, errMsg string) {
			if !hookProgress || !rep.Enabled() {
				return
			}
			switch status {
			case jobs.StatusComplete:
				_ = rep.Send(progress.StatusOK, "job complete")
			case jobs.StatusFailed:
				msg := errMsg
				if msg == "" {
					msg = "job failed"
				}
				_ = rep.Send(progress.StatusError, msg)
			default:
				_ = rep.Send(progress.StatusError, string(status))
			}
		},
	}
}

func (s *Server) effectiveRawExecEnabled() bool {
	if !s.cfg.RawExecEnabled {
		return false
	}
	if s.cfg.Profile == "runtime" && os.Getenv("FENPOD_AGENT_ALLOW_RAW_EXEC") != "1" {
		return false
	}
	return true
}
