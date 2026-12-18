package taskhistory

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const fileName = "task-history.jsonl"

// maxPersistStreamBytes caps stdout/stderr written to disk (audit trail, not full capture).
const maxPersistStreamBytes = 256 << 10 // 256 KiB per stream

// StaleInFlightError is recorded when the agent restarts while a job was still queued/running.
const StaleInFlightError = "agent restarted while job was in-flight (stale persisted status)"

// Entry is one append-only job history record. Older lines may omit newer fields.
type Entry struct {
	TS         string   `json:"ts"`
	JobID      string   `json:"job_id"`
	TaskType   string   `json:"task_type,omitempty"`
	Command    []string `json:"command,omitempty"`
	Status     string   `json:"status"`
	ExitCode   int      `json:"exit_code,omitempty"`
	Error      string   `json:"error,omitempty"`
	StartedAt  string   `json:"started_at,omitempty"`
	FinishedAt string   `json:"finished_at,omitempty"`
	Stdout     string   `json:"stdout,omitempty"`
	Stderr     string   `json:"stderr,omitempty"`
}

// Snapshot is the full job state persisted to disk. Persistence is audit-only; the agent
// never replays or re-executes jobs from this file on startup.
type Snapshot struct {
	JobID      string
	TaskType   string
	Command    []string
	Status     string
	ExitCode   int
	Error      string
	StartedAt  time.Time
	FinishedAt time.Time
	Stdout     string
	Stderr     string
}

func path(workdir string) string {
	return filepath.Join(strings.TrimSpace(workdir), "logs", fileName)
}

func capStream(s string) string {
	if len(s) <= maxPersistStreamBytes {
		return s
	}
	return s[:maxPersistStreamBytes] + "\n… (truncated for disk persistence)"
}

func appendEntry(workdir string, entry Entry) {
	line, err := json.Marshal(entry)
	if err != nil {
		return
	}
	line = append(line, '\n')
	logPath := path(workdir)
	_ = os.MkdirAll(filepath.Dir(logPath), 0o755)
	f, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	_, _ = f.Write(line)
	_ = f.Close()
}

// Persist appends a job snapshot to task-history.jsonl.
func Persist(workdir string, snap Snapshot) {
	workdir = strings.TrimSpace(workdir)
	snap.JobID = strings.TrimSpace(snap.JobID)
	if workdir == "" || snap.JobID == "" {
		return
	}
	entry := Entry{
		TS:       time.Now().UTC().Format(time.RFC3339Nano),
		JobID:    snap.JobID,
		TaskType: strings.TrimSpace(snap.TaskType),
		Command:  append([]string(nil), snap.Command...),
		Status:   strings.TrimSpace(snap.Status),
		ExitCode: snap.ExitCode,
		Error:    strings.TrimSpace(snap.Error),
		Stdout:   capStream(snap.Stdout),
		Stderr:   capStream(snap.Stderr),
	}
	if !snap.StartedAt.IsZero() {
		entry.StartedAt = snap.StartedAt.UTC().Format(time.RFC3339Nano)
	}
	if !snap.FinishedAt.IsZero() {
		entry.FinishedAt = snap.FinishedAt.UTC().Format(time.RFC3339Nano)
	}
	appendEntry(workdir, entry)
}

// Record appends a minimal task history line (backward compatible).
func Record(workdir, taskType, jobID, status string, exitCode int, errMsg string) {
	Persist(workdir, Snapshot{
		JobID:    jobID,
		TaskType: taskType,
		Command:  []string{FormatCommand(taskType)},
		Status:   status,
		ExitCode: exitCode,
		Error:    errMsg,
	})
}

func readAll(workdir string) ([]Entry, error) {
	b, err := os.ReadFile(path(workdir))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	out := make([]Entry, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var entry Entry
		if json.Unmarshal([]byte(line), &entry) == nil && entry.JobID != "" {
			out = append(out, entry)
		}
	}
	return out, nil
}

func Recent(workdir string, max int) ([]Entry, error) {
	if max <= 0 {
		max = 50
	}
	all, err := readAll(workdir)
	if err != nil {
		return nil, err
	}
	if len(all) > max {
		all = all[len(all)-max:]
	}
	return all, nil
}

// RecentUnique returns the latest record per job id, newest jobs first.
func RecentUnique(workdir string, maxJobs int) ([]Entry, error) {
	if maxJobs <= 0 {
		maxJobs = 50
	}
	all, err := readAll(workdir)
	if err != nil {
		return nil, err
	}
	latest := make(map[string]Entry, len(all))
	order := make([]string, 0, len(all))
	for _, entry := range all {
		if _, seen := latest[entry.JobID]; !seen {
			order = append(order, entry.JobID)
		}
		latest[entry.JobID] = entry
	}
	out := make([]Entry, 0, len(latest))
	for i := len(order) - 1; i >= 0 && len(out) < maxJobs; i-- {
		out = append(out, latest[order[i]])
	}
	return out, nil
}

// MaxJobSeq scans history and returns the highest numeric job-N suffix seen.
func MaxJobSeq(workdir string) int {
	all, err := readAll(workdir)
	if err != nil {
		return 0
	}
	max := 0
	for _, entry := range all {
		if n := parseJobSeq(entry.JobID); n > max {
			max = n
		}
	}
	return max
}

func parseJobSeq(id string) int {
	id = strings.TrimSpace(id)
	if !strings.HasPrefix(id, "job-") {
		return 0
	}
	n, err := strconv.Atoi(strings.TrimPrefix(id, "job-"))
	if err != nil || n < 0 {
		return 0
	}
	return n
}

func FormatCommand(taskType string) string {
	if taskType == "" {
		return "<task>"
	}
	return "task:" + taskType
}

// EntryCommand returns a human-readable command label for a history entry.
func EntryCommand(entry Entry) string {
	if len(entry.Command) > 0 {
		return strings.Join(entry.Command, " ")
	}
	return FormatCommand(entry.TaskType)
}

// IsInFlightStatus reports whether a persisted status means the job never finished.
func IsInFlightStatus(status string) bool {
	switch strings.TrimSpace(strings.ToLower(status)) {
	case "running", "queued":
		return true
	default:
		return false
	}
}

// CloseStaleRunning appends failed snapshots for jobs whose latest history row is still in-flight.
func CloseStaleRunning(workdir string) int {
	workdir = strings.TrimSpace(workdir)
	if workdir == "" {
		return 0
	}
	rows, err := RecentUnique(workdir, 10000)
	if err != nil {
		return 0
	}
	closed := 0
	now := time.Now().UTC()
	for _, entry := range rows {
		if !IsInFlightStatus(entry.Status) {
			continue
		}
		started := now
		if entry.StartedAt != "" {
			if parsed, err := time.Parse(time.RFC3339Nano, entry.StartedAt); err == nil {
				started = parsed.UTC()
			}
		} else if entry.TS != "" {
			if parsed, err := time.Parse(time.RFC3339Nano, entry.TS); err == nil {
				started = parsed.UTC()
			}
		}
		Persist(workdir, Snapshot{
			JobID:      entry.JobID,
			TaskType:   entry.TaskType,
			Command:    append([]string(nil), entry.Command...),
			Status:     "failed",
			ExitCode:   -1,
			Error:      StaleInFlightError,
			StartedAt:  started,
			FinishedAt: now,
		})
		closed++
	}
	return closed
}

// Lookup returns the most recent history entry for a job id.
func Lookup(workdir, jobID string) (Entry, bool) {
	jobID = strings.TrimSpace(jobID)
	if jobID == "" {
		return Entry{}, false
	}
	all, err := readAll(workdir)
	if err != nil {
		return Entry{}, false
	}
	for i := len(all) - 1; i >= 0; i-- {
		if all[i].JobID == jobID {
			return all[i], true
		}
	}
	return Entry{}, false
}
