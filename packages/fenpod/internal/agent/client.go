package agent

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

// ExitCatalogReboot matches agent CatalogRebootExit / Python CATALOG_PLAN_EXIT_REBOOT.
const ExitCatalogReboot = 301

type Info struct {
	SetupPhase         string
	InstallHandoffHint string
	Ready              bool
	HandoffSafe        bool
	UptimeSeconds      int // agent process uptime
	OSUptimeSeconds    int // guest OS uptime (GetTickCount / LastBoot skew-aware)
	Workdir            string
	Version            string // agent semver from /v1/info
	Protocols          any    // protocols object (or nil for pre-registry agents)
	Raw                map[string]any
}

type JobResult struct {
	JobID    string
	Status   string
	ExitCode *int
	Stdout   string
	Stderr   string
	Error    string
}

type TaskResult struct {
	Mode     string
	OK       bool
	Data     map[string]any
	JobID    string
	Error    string
	ExitCode *int
	HTTPCode int
}

type TaskRunResult struct {
	OK       bool
	ExitCode int
	Data     map[string]any
	Stdout   string
	Stderr   string
	Error    string
	JobID    string
}

type Client struct {
	BaseURL string
	Token   string
	Timeout time.Duration
}

func (c Client) timeout(override time.Duration) time.Duration {
	if override > 0 {
		return override
	}
	if c.Timeout > 0 {
		return c.Timeout
	}
	return 300 * time.Second
}

func (c Client) request(method, path string, body any, auth bool, timeout time.Duration) (int, any, error) {
	url := strings.TrimRight(c.BaseURL, "/") + path
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return 0, nil, err
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, url, reader)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if auth && strings.TrimSpace(c.Token) != "" {
		req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(c.Token))
	}
	httpClient := &http.Client{Timeout: timeout}
	resp, err := httpClient.Do(req)
	if err != nil {
		return 0, err.Error(), err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if len(raw) == 0 {
		return resp.StatusCode, nil, nil
	}
	var parsed any
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return resp.StatusCode, string(raw), nil
	}
	return resp.StatusCode, parsed, nil
}

func (c Client) Health(timeout time.Duration) bool {
	code, _, err := c.request(http.MethodGet, "/v1/health", nil, false, c.timeout(timeout))
	return err == nil && code == 200
}

func (c Client) Info(timeout time.Duration) *Info {
	code, body, err := c.request(http.MethodGet, "/v1/info", nil, true, c.timeout(timeout))
	if err != nil || code != 200 {
		return nil
	}
	m, ok := body.(map[string]any)
	if !ok {
		return nil
	}
	hint, _ := m["installHandoffHint"].(string)
	if hint == "" {
		hint, _ = m["install_handoff_hint"].(string)
	}
	phase, _ := m["setupPhase"].(string)
	uptime := 0
	if p := intPtr(m["uptimeSeconds"]); p != nil {
		uptime = *p
	} else if p := intPtr(m["uptime_seconds"]); p != nil {
		uptime = *p
	}
	osUp := 0
	if p := intPtr(m["osUptimeSeconds"]); p != nil {
		osUp = *p
	} else if p := intPtr(m["os_uptime_seconds"]); p != nil {
		osUp = *p
	}
	workdir, _ := m["workdir"].(string)
	ver, _ := m["version"].(string)
	return &Info{
		SetupPhase:         phase,
		InstallHandoffHint: hint,
		Ready:              m["ready"] == true,
		HandoffSafe:        m["handoffSafe"] == true,
		UptimeSeconds:      uptime,
		OSUptimeSeconds:    osUp,
		Workdir:            workdir,
		Version:            ver,
		Protocols:          m["protocols"],
		Raw:                m,
	}
}

func (c Client) ReadyDetail(timeout time.Duration) (bool, string) {
	code, body, err := c.request(http.MethodGet, "/v1/ready", nil, true, c.timeout(timeout))
	if err != nil || code == 0 {
		if err != nil {
			return false, err.Error()
		}
		return false, fmt.Sprint(body)
	}
	if code == 200 {
		if m, ok := body.(map[string]any); ok && m["ready"] == true {
			return true, ""
		}
	}
	if code == 401 {
		return false, "agent token mismatch (HTTP 401) — host ~/.fenpod/qemu/<vm>/.fenpod/agent-token.txt may differ from token embedded in the repacked install ISO; delete fenpod-arm64-install-*.iso cache and re-run create-vm"
	}
	detail := "agent /v1/ready not ok"
	if m, ok := body.(map[string]any); ok {
		phase, _ := m["setupPhase"].(string)
		hint, _ := m["installHandoffHint"].(string)
		if reasons, ok := m["reasons"].([]any); ok && len(reasons) > 0 {
			parts := make([]string, 0, len(reasons))
			for _, r := range reasons {
				parts = append(parts, fmt.Sprint(r))
			}
			detail = strings.Join(parts, "; ")
		} else if hint != "" {
			detail = hint
		} else if phase != "" {
			detail = "setupPhase=" + phase
		}
	}
	return false, detail
}

func (c Client) Ready(timeout time.Duration) bool {
	ok, _ := c.ReadyDetail(timeout)
	return ok
}

func intPtr(v any) *int {
	switch t := v.(type) {
	case float64:
		n := int(t)
		return &n
	case int:
		return &t
	case int64:
		n := int(t)
		return &n
	default:
		return nil
	}
}

func (c Client) parseTaskResponse(code int, body any) TaskResult {
	m, ok := body.(map[string]any)
	if !ok {
		msg := fmt.Sprint(body)
		if msg == "" || msg == "<nil>" {
			msg = fmt.Sprintf("agent task HTTP %d", code)
		}
		exit := 1
		return TaskResult{Mode: "sync", OK: false, Error: msg, ExitCode: &exit, HTTPCode: code}
	}
	mode, _ := m["mode"].(string)
	if mode == "" {
		mode = "sync"
	}
	var data map[string]any
	switch raw := m["data"].(type) {
	case map[string]any:
		data = raw
	case string:
		var parsed map[string]any
		if json.Unmarshal([]byte(raw), &parsed) == nil {
			data = parsed
		}
	}
	jobID, _ := m["jobId"].(string)
	errMsg, _ := m["error"].(string)
	errMsg = strings.TrimSpace(errMsg)
	return TaskResult{
		Mode:     mode,
		OK:       m["ok"] == true,
		Data:     data,
		JobID:    jobID,
		Error:    errMsg,
		ExitCode: intPtr(m["exitCode"]),
		HTTPCode: code,
	}
}

func (c Client) PostTask(taskType string, payload map[string]any, timeout time.Duration) TaskResult {
	taskType = strings.Trim(strings.TrimSpace(taskType), "/")
	if payload == nil {
		payload = map[string]any{}
	}
	if timeout <= 0 {
		timeout = 60 * time.Second
	}
	code, body, err := c.request(http.MethodPost, "/v1/tasks/"+taskType, map[string]any{"payload": payload}, true, timeout)
	if err != nil {
		exit := 1
		return TaskResult{Mode: "sync", OK: false, Error: err.Error(), ExitCode: &exit, HTTPCode: code}
	}
	if code >= 400 {
		if _, ok := body.(map[string]any); !ok {
			msg := fmt.Sprint(body)
			if msg == "" || msg == "<nil>" {
				msg = fmt.Sprintf("agent task HTTP %d", code)
			}
			exit := 1
			return TaskResult{Mode: "sync", OK: false, Error: msg, ExitCode: &exit, HTTPCode: code}
		}
	}
	return c.parseTaskResponse(code, body)
}

func (c Client) jobStream(jobID, stream string) string {
	code, body, err := c.request(http.MethodGet, "/v1/jobs/"+jobID+"/"+stream, nil, true, 30*time.Second)
	if err != nil || code != 200 {
		return ""
	}
	switch t := body.(type) {
	case string:
		return t
	case map[string]any:
		if content, ok := t["content"]; ok {
			return fmt.Sprint(content)
		}
		raw, _ := json.Marshal(t)
		return string(raw)
	default:
		return ""
	}
}

// WaitJobOptions configures async job polling.
type WaitJobOptions struct {
	Timeout time.Duration
	// OnTick is called about every TickEvery while the job is still running.
	OnTick    func(elapsed time.Duration, status string)
	TickEvery time.Duration
	// AgentDownGrace is how long consecutive poll failures may persist before
	// probing /v1/health and treating a dead agent as an interrupt (exit -1).
	// Zero uses the default (90s).
	AgentDownGrace time.Duration
}

func (c Client) WaitJob(jobID string, timeout time.Duration) JobResult {
	return c.WaitJobOpts(jobID, WaitJobOptions{Timeout: timeout})
}

func (c Client) WaitJobOpts(jobID string, opts WaitJobOptions) JobResult {
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = c.timeout(0)
	}
	tickEvery := opts.TickEvery
	if tickEvery <= 0 {
		tickEvery = 45 * time.Second
	}
	started := time.Now()
	deadline := started.Add(timeout)
	nextTick := started.Add(tickEvery)
	status := "queued"
	var exitCode *int
	jobError := ""
	lastPollErr := ""
	var pollFailSince time.Time
	agentDownGrace := opts.AgentDownGrace
	if agentDownGrace <= 0 {
		agentDownGrace = 90 * time.Second
	}
	for time.Now().Before(deadline) {
		if opts.OnTick != nil && !time.Now().Before(nextTick) {
			opts.OnTick(time.Since(started).Round(time.Second), status)
			nextTick = time.Now().Add(tickEvery)
		}
		code, body, err := c.request(http.MethodGet, "/v1/jobs/"+jobID, nil, true, 10*time.Second)
		if err == nil && code == 404 {
			return JobResult{
				JobID:    jobID,
				Status:   "not_found",
				ExitCode: intPtr(1),
				Stderr:   fmt.Sprintf("agent job %s not found while polling (agent may have restarted; job was in-memory only)", jobID),
				Error:    "job not found",
			}
		}
		if err != nil || code != 200 {
			if err != nil {
				lastPollErr = err.Error()
			} else {
				lastPollErr = fmt.Sprintf("HTTP %d polling job", code)
			}
			if pollFailSince.IsZero() {
				pollFailSince = time.Now()
			}
			// Fast-fail when the agent stays unreachable so catalog-plan / guest
			// packages can wait for reboot and retry instead of burning the full
			// WaitJob budget on a dead guest process.
			if time.Since(pollFailSince) >= agentDownGrace && !c.Health(5*time.Second) {
				downFor := time.Since(pollFailSince).Round(time.Second)
				status = "failed"
				exitCode = intPtr(-1)
				jobError = "agent unreachable while job was in-flight (agent may have restarted); last poll error: " + lastPollErr
				fmt.Fprintf(os.Stderr,
					"wait-job %s: agent unreachable for %s (grace=%s) — interrupting job (exit=-1); last poll: %s\n",
					jobID, downFor, agentDownGrace.Round(time.Second), lastPollErr,
				)
				break
			}
			time.Sleep(500 * time.Millisecond)
			continue
		}
		lastPollErr = ""
		pollFailSince = time.Time{}
		m, ok := body.(map[string]any)
		if !ok {
			lastPollErr = "invalid job JSON"
			if pollFailSince.IsZero() {
				pollFailSince = time.Now()
			}
			time.Sleep(500 * time.Millisecond)
			continue
		}
		if s, _ := m["status"].(string); s != "" {
			status = s
		}
		if e, _ := m["error"].(string); strings.TrimSpace(e) != "" {
			jobError = strings.TrimSpace(e)
		}
		exitCode = intPtr(m["exitCode"])
		if m["persisted"] == true && (status == "running" || status == "queued") {
			status = "failed"
			exitCode = intPtr(-1)
			if jobError == "" {
				jobError = "agent restarted while job was in-flight (stale persisted status)"
			}
			break
		}
		if status == "complete" || status == "failed" || status == "cancelled" || status == "timeout" {
			break
		}
		time.Sleep(500 * time.Millisecond)
	}
	if status == "queued" || status == "running" {
		// Poll budget exhausted while the guest job is still in flight.
		agentDown := !pollFailSince.IsZero() &&
			time.Since(pollFailSince) >= agentDownGrace &&
			lastPollErr != "" &&
			!c.Health(5*time.Second)
		if agentDown {
			status = "failed"
			exitCode = intPtr(-1)
			jobError = "agent unreachable while job was in-flight (agent may have restarted); last poll error: " + lastPollErr
			fmt.Fprintf(os.Stderr,
				"wait-job %s: poll budget exhausted with agent down — interrupting job (exit=-1); last poll: %s\n",
				jobID, lastPollErr,
			)
		} else {
			prevStatus := status
			status = "timeout"
			exitCode = intPtr(124)
			if jobError == "" {
				jobError = "agent task job timed out"
			}
			if lastPollErr != "" {
				jobError = jobError + "; last poll error: " + lastPollErr
			}
			fmt.Fprintf(os.Stderr,
				"wait-job %s: timed out after %s (last status=%s); last poll: %s\n",
				jobID, timeout.Round(time.Second), prevStatus, lastPollErr,
			)
		}
	}
	if opts.OnTick != nil {
		opts.OnTick(time.Since(started).Round(time.Second), status)
	}
	stdout := c.jobStream(jobID, "stdout")
	stderr := strings.TrimSpace(c.jobStream(jobID, "stderr"))
	if stderr == "" && jobError != "" {
		stderr = jobError
	}
	return JobResult{
		JobID:    jobID,
		Status:   status,
		ExitCode: exitCode,
		Stdout:   stdout,
		Stderr:   stderr,
		Error:    jobError,
	}
}

// CancelJob asks the guest to stop a job (and the installer it started). A job
// that already finished is not an error.
func (c Client) CancelJob(jobID string, timeout time.Duration) error {
	if strings.TrimSpace(jobID) == "" {
		return nil
	}
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	code, _, err := c.request(http.MethodPost, "/v1/jobs/"+jobID+"/cancel", nil, true, timeout)
	if err != nil {
		return err
	}
	if code == http.StatusOK || code == http.StatusConflict || code == http.StatusNotFound {
		return nil // stopped, already finished, or gone with an agent restart
	}
	return fmt.Errorf("cancel job %s: HTTP %d", jobID, code)
}

// inFlight holds the guest jobs this process is waiting for, so an interrupted
// command (Ctrl-C) can stop them instead of leaving an install running in the VM.
var inFlight = struct {
	mu   sync.Mutex
	jobs map[string]Client
}{jobs: map[string]Client{}}

func trackJob(c Client, jobID string) (done func()) {
	inFlight.mu.Lock()
	inFlight.jobs[jobID] = c
	inFlight.mu.Unlock()
	return func() {
		inFlight.mu.Lock()
		delete(inFlight.jobs, jobID)
		inFlight.mu.Unlock()
	}
}

// CancelInFlightJobs asks the guest to stop every job this process is waiting
// for. It returns how many cancel requests the guest accepted and how many
// failed. For use when the command is interrupted: without it the guest carries
// on installing with nobody watching.
func CancelInFlightJobs(timeout time.Duration) (stopped, failed int) {
	inFlight.mu.Lock()
	jobs := make(map[string]Client, len(inFlight.jobs))
	for id, c := range inFlight.jobs {
		jobs[id] = c
	}
	inFlight.mu.Unlock()
	for id, c := range jobs {
		if err := c.CancelJob(id, timeout); err != nil {
			failed++
		} else {
			stopped++
		}
	}
	return stopped, failed
}

// InterruptCancelMessage words the outcome of CancelInFlightJobs for the user.
// It is empty when there was nothing to stop.
func InterruptCancelMessage(stopped, failed int) string {
	switch {
	case stopped == 0 && failed == 0:
		return ""
	case failed == 0:
		return "Interrupted: the running install in the VM was stopped."
	case stopped == 0:
		return "Interrupted: the running install in the VM could not be stopped and may still be running in the VM."
	default:
		return fmt.Sprintf("Interrupted: %d of %d running installs in the VM could not be stopped and may still be running in the VM.", failed, stopped+failed)
	}
}

// RunTaskOptions configures PostTask + WaitJob for a structured agent task.
type RunTaskOptions struct {
	Timeout   time.Duration
	OnTick    func(elapsed time.Duration, status string)
	TickEvery time.Duration
}

func (c Client) RunTask(taskType string, payload map[string]any, timeout time.Duration) TaskRunResult {
	return c.RunTaskOpts(taskType, payload, RunTaskOptions{Timeout: timeout})
}

func (c Client) RunTaskOpts(taskType string, payload map[string]any, opts RunTaskOptions) TaskRunResult {
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = 600 * time.Second
	}
	// Sync tasks (e.g. fenpod.optional-features-apply / DISM) run entirely inside the
	// POST response. Cap async accept separately below once mode is known would require
	// a round-trip; async handlers return jobId in milliseconds, so using the full
	// package budget here is safe and avoids 90s Client.Timeout on long sync work.
	postTimeout := timeout
	if postTimeout < 90*time.Second {
		postTimeout = 90 * time.Second
	}
	task := c.PostTask(taskType, payload, postTimeout)
	if task.HTTPCode >= 400 && task.Mode != "async" {
		exit := 1
		if task.ExitCode != nil {
			exit = *task.ExitCode
		}
		return TaskRunResult{
			OK: false, ExitCode: exit, Data: task.Data,
			Stderr: task.Error, Error: task.Error, JobID: task.JobID,
		}
	}
	if task.Mode == "async" {
		if task.JobID == "" {
			return TaskRunResult{OK: false, ExitCode: 1, Error: "agent async task missing jobId"}
		}
		done := trackJob(c, task.JobID)
		job := c.WaitJobOpts(task.JobID, WaitJobOptions{
			Timeout: timeout, OnTick: opts.OnTick, TickEvery: opts.TickEvery,
		})
		done()
		stoppedInGuest := false
		if job.Status == "timeout" {
			// The host stops waiting: stop the guest too, or the job runs on
			// unwatched and gets in the way of the next attempt.
			stoppedInGuest = c.CancelJob(task.JobID, 15*time.Second) == nil
		}
		if job.Status == "not_found" {
			return TaskRunResult{
				OK: false, ExitCode: 1, Stdout: job.Stdout, Stderr: job.Stderr,
				Error: job.Stderr, JobID: task.JobID,
			}
		}
		var data map[string]any
		stdout := job.Stdout
		if strings.TrimSpace(stdout) != "" {
			var parsed map[string]any
			if json.Unmarshal([]byte(strings.TrimSpace(stdout)), &parsed) == nil {
				data = parsed
			}
		}
		exit := 1
		if job.ExitCode != nil {
			exit = *job.ExitCode
		}
		ok := job.Status == "complete" && (exit == 0 || exit == ExitCatalogReboot)
		errMsg := strings.TrimSpace(job.Stderr)
		if errMsg == "" {
			errMsg = strings.TrimSpace(job.Error)
		}
		if job.Status == "timeout" {
			if errMsg == "" {
				errMsg = "agent task job timed out"
			}
			if stoppedInGuest {
				errMsg += " (the job in the VM was stopped)"
			}
			exit = 124
			ok = false
		} else if job.Status == "failed" {
			ok = false
			if errMsg == "" {
				errMsg = fmt.Sprintf("agent task job failed (exit %d)", exit)
			}
		}
		return TaskRunResult{
			OK: ok, ExitCode: exit, Data: data, Stdout: stdout,
			Stderr: job.Stderr, Error: errMsg, JobID: task.JobID,
		}
	}
	exit := 0
	if !task.OK {
		exit = 1
	}
	if task.ExitCode != nil {
		exit = *task.ExitCode
	}
	stdout := ""
	if task.Data != nil {
		raw, _ := json.Marshal(task.Data)
		stdout = string(raw)
	}
	return TaskRunResult{
		OK: task.OK, ExitCode: exit, Data: task.Data,
		Stdout: stdout, Stderr: task.Error, Error: task.Error,
	}
}
