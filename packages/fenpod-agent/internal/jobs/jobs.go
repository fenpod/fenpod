package jobs

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/observability"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/taskhistory"
	"time"
)

// Status represents job lifecycle state.
type Status string

const (
	StatusQueued    Status = "queued"
	StatusRunning   Status = "running"
	StatusComplete  Status = "complete"
	StatusFailed    Status = "failed"
	StatusCancelled Status = "cancelled"
	StatusTimeout   Status = "timeout"
	StatusUnknown   Status = "unknown"

	// ExitCatalogReboot is a durable checkpoint: task succeeded and the guest
	// scheduled a reboot. Host must wait for /v1/ready (+ min uptime) then retry.
	ExitCatalogReboot = 301
)

// CreateRequest is the JSON body for POST /v1/jobs.
type CreateRequest struct {
	Command []string          `json:"command"`
	Env     map[string]string `json:"env,omitempty"`
	WorkDir string            `json:"workDir,omitempty"`
	Timeout int               `json:"timeoutSeconds,omitempty"`
}

// Job is an async command execution record.
type Job struct {
	ID         string    `json:"id"`
	TaskType   string    `json:"taskType,omitempty"`
	Status     Status    `json:"status"`
	Command    []string  `json:"command"`
	ExitCode   *int      `json:"exitCode,omitempty"`
	Stdout     string    `json:"-"`
	Stderr     string    `json:"-"`
	Error      string    `json:"error,omitempty"`
	StartedAt  time.Time `json:"startedAt"`
	FinishedAt time.Time `json:"finishedAt,omitempty"`
}

// Manager runs jobs in memory with bounded stdout/stderr capture.
type Manager struct {
	mu      sync.RWMutex
	jobs    map[string]*jobRecord
	seq     int
	workdir string
}

type jobRecord struct {
	Job
	cancel context.CancelFunc
}

// NewManager creates an in-memory job manager. When workdir is set, job ids continue
// from persisted history and jobs are appended to task-history.jsonl for audit after
// restarts (no automatic replay).
func NewManager(workdir string) *Manager {
	workdir = strings.TrimSpace(workdir)
	if workdir != "" {
		taskhistory.CloseStaleRunning(workdir)
	}
	return &Manager{
		jobs:    make(map[string]*jobRecord),
		seq:     taskhistory.MaxJobSeq(workdir),
		workdir: workdir,
	}
}

// JobHooks optional callbacks for logging/progress integration.
type JobHooks struct {
	OnStdoutLine func(line string)
	OnStart      func()
	OnFinish     func(status Status, exitCode int, errMsg string)
}

// Create enqueues and starts a job asynchronously.
func (m *Manager) Create(req CreateRequest, hooks *JobHooks) (*Job, error) {
	if len(req.Command) == 0 {
		return nil, errors.New("command is required")
	}

	m.mu.Lock()
	m.seq++
	id := fmt.Sprintf("job-%d", m.seq)
	ctx, cancel := context.WithCancel(context.Background())
	if req.Timeout > 0 {
		var cancelTimeout context.CancelFunc
		ctx, cancelTimeout = context.WithTimeout(ctx, time.Duration(req.Timeout)*time.Second)
		cancel = func() {
			cancelTimeout()
			cancel()
		}
	}
	rec := &jobRecord{
		Job: Job{
			ID:        id,
			Status:    StatusQueued,
			Command:   append([]string(nil), req.Command...),
			StartedAt: time.Now().UTC(),
		},
		cancel: cancel,
	}
	m.jobs[id] = rec
	m.mu.Unlock()
	m.persist(rec)

	go m.run(ctx, rec, req, hooks)
	return m.snapshot(rec), nil
}

func (m *Manager) run(ctx context.Context, rec *jobRecord, req CreateRequest, hooks *JobHooks) {
	end := observability.Default().BeginJob(rec.ID, strings.Join(rec.Command, " "), "")
	defer end()
	m.setStatus(rec, StatusRunning)
	if hooks != nil && hooks.OnStart != nil {
		hooks.OnStart()
	}

	cmd := exec.CommandContext(ctx, req.Command[0], req.Command[1:]...)
	if req.WorkDir != "" {
		cmd.Dir = req.WorkDir
	}
	if len(req.Env) > 0 {
		cmd.Env = os.Environ()
		for k, v := range req.Env {
			cmd.Env = append(cmd.Env, fmt.Sprintf("%s=%s", k, v))
		}
	}

	stdoutBuf := newCappedBuffer(maxJobCaptureBytes)
	stderrBuf := newCappedBuffer(maxJobCaptureBytes)
	stdoutWriter := io.Writer(stdoutBuf)
	if hooks != nil && hooks.OnStdoutLine != nil {
		stdoutWriter = &lineTee{buf: stdoutBuf, onLine: hooks.OnStdoutLine}
	}
	cmd.Stdout = stdoutWriter
	cmd.Stderr = stderrBuf

	err := cmd.Run()
	stdout := stdoutBuf.String()
	stderr := stderrBuf.String()

	finish := func(status Status, code int, stdout, stderr, errMsg string) {
		// Persist terminal status before hooks; progress POST must not delay polling.
		m.finish(rec, status, code, stdout, stderr, errMsg)
		if hooks != nil && hooks.OnFinish != nil {
			hooks.OnFinish(status, code, errMsg)
		}
	}

	if ctx.Err() == context.DeadlineExceeded {
		finish(StatusTimeout, -1, stdout, stderr, "timeout exceeded")
		return
	}
	if ctx.Err() == context.Canceled {
		finish(StatusCancelled, -1, stdout, stderr, "cancelled")
		return
	}
	if err != nil {
		code := exitCode(err)
		finish(StatusFailed, code, stdout, stderr, err.Error())
		return
	}
	finish(StatusComplete, 0, stdout, stderr, "")
}

func exitCode(err error) int {
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return exitErr.ExitCode()
	}
	return 1
}

func (m *Manager) setStatus(rec *jobRecord, status Status) {
	m.mu.Lock()
	rec.Status = status
	m.mu.Unlock()
	m.persist(rec)
}

func taskCommandLabel(taskType string) []string {
	if strings.TrimSpace(taskType) == "" {
		return []string{"<task>"}
	}
	return []string{"task:" + strings.TrimSpace(taskType)}
}

func (m *Manager) finish(rec *jobRecord, status Status, code int, stdout, stderr, errMsg string) {
	m.mu.Lock()
	rec.Status = status
	rec.Stdout = stdout
	rec.Stderr = stderr
	rec.Error = errMsg
	rec.FinishedAt = time.Now().UTC()
	if code >= 0 {
		rec.ExitCode = &code
	}
	m.mu.Unlock()
	m.persist(rec)
}

func (m *Manager) persist(rec *jobRecord) {
	if strings.TrimSpace(m.workdir) == "" {
		return
	}
	m.mu.RLock()
	code := -1
	if rec.ExitCode != nil {
		code = *rec.ExitCode
	}
	snap := taskhistory.Snapshot{
		JobID:      rec.ID,
		TaskType:   rec.TaskType,
		Command:    append([]string(nil), rec.Command...),
		Status:     string(rec.Status),
		ExitCode:   code,
		Error:      rec.Error,
		StartedAt:  rec.StartedAt,
		FinishedAt: rec.FinishedAt,
		Stdout:     rec.Stdout,
		Stderr:     rec.Stderr,
	}
	m.mu.RUnlock()
	taskhistory.Persist(m.workdir, snap)
}

// CreateFunc runs an in-process task asynchronously (Go tasks, not subprocess).
func (m *Manager) CreateFunc(taskType string, fn func(ctx context.Context) (exitCode int, stdout, stderr, errMsg string)) (*Job, error) {
	if fn == nil {
		return nil, errors.New("task function is required")
	}
	m.mu.Lock()
	m.seq++
	id := fmt.Sprintf("job-%d", m.seq)
	ctx, cancel := context.WithCancel(context.Background())
	rec := &jobRecord{
		Job: Job{
			ID:        id,
			Status:    StatusQueued,
			TaskType:  strings.TrimSpace(taskType),
			Command:   taskCommandLabel(taskType),
			StartedAt: time.Now().UTC(),
		},
		cancel: cancel,
	}
	m.jobs[id] = rec
	m.mu.Unlock()
	m.persist(rec)
	go func() {
		end := observability.Default().BeginJob(rec.ID, strings.Join(rec.Command, " "), rec.TaskType)
		defer end()
		m.setStatus(rec, StatusRunning)
		code, stdout, stderr, errMsg := fn(ctx)
		status := StatusComplete
		if ctx.Err() == context.Canceled {
			m.finish(rec, StatusCancelled, -1, stdout, stderr, "cancelled")
			return
		}
		// Exit 301 is success-with-reboot (catalog / optional-features / Sumex).
		if errMsg != "" || (code != 0 && code != ExitCatalogReboot) {
			status = StatusFailed
		}
		m.finish(rec, status, code, stdout, stderr, errMsg)
	}()
	return m.snapshot(rec), nil
}

// snapshotLocked copies a job while the caller already holds m.mu (RLock or Lock).
// Do not call snapshotLocked after acquiring RLock recursively — Go's RWMutex is not
// reentrant and deadlocks when a writer is waiting (Get/List used to nest RLock).
func (m *Manager) snapshotLocked(rec *jobRecord) *Job {
	copy := rec.Job
	if rec.ExitCode != nil {
		v := *rec.ExitCode
		copy.ExitCode = &v
	}
	return &copy
}

func (m *Manager) snapshot(rec *jobRecord) *Job {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.snapshotLocked(rec)
}

// Get returns a job by id.
func (m *Manager) Get(id string) (*Job, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	rec, ok := m.jobs[id]
	if !ok {
		return nil, false
	}
	return m.snapshotLocked(rec), true
}

// List returns all jobs.
func (m *Manager) List() []*Job {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]*Job, 0, len(m.jobs))
	for _, rec := range m.jobs {
		out = append(out, m.snapshotLocked(rec))
	}
	return out
}

// Stdout returns captured stdout for a job.
func (m *Manager) Stdout(id string) (string, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	rec, ok := m.jobs[id]
	if !ok {
		return "", false
	}
	return rec.Stdout, true
}

// Stderr returns captured stderr for a job.
func (m *Manager) Stderr(id string) (string, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	rec, ok := m.jobs[id]
	if !ok {
		return "", false
	}
	return rec.Stderr, true
}

// Cancel attempts to cancel a running or queued job.
func (m *Manager) Cancel(id string) (*Job, error) {
	m.mu.Lock()
	rec, ok := m.jobs[id]
	if !ok {
		m.mu.Unlock()
		return nil, fmt.Errorf("job not found: %s", id)
	}
	switch rec.Status {
	case StatusComplete, StatusFailed, StatusCancelled, StatusTimeout:
		out := m.snapshotLocked(rec)
		m.mu.Unlock()
		return out, fmt.Errorf("job already finished: %s", rec.Status)
	}
	cancel := rec.cancel
	rec.Status = StatusCancelled
	rec.FinishedAt = time.Now().UTC()
	code := -1
	rec.ExitCode = &code
	out := m.snapshotLocked(rec)
	m.mu.Unlock()
	// Cancel the context outside the lock so the job goroutine can finish()/Lock.
	if cancel != nil {
		cancel()
	}
	m.persist(rec)
	return out, nil
}

// Platform returns the OS for job execution diagnostics.
func Platform() string {
	return runtime.GOOS
}

type lineTee struct {
	buf    *cappedBuffer
	onLine func(string)
	remain []byte
}

func (t *lineTee) Write(p []byte) (int, error) {
	n, err := t.buf.Write(p)
	chunk := append(t.remain, p...)
	lines := bytes.Split(chunk, []byte("\n"))
	t.remain = lines[len(lines)-1]
	for _, line := range lines[:len(lines)-1] {
		t.onLine(string(line))
	}
	return n, err
}
