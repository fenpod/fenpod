package deployprogress

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod-core/progress"
)

// Publisher owns the host→guest DeployProgress snapshot.
type Publisher struct {
	mu          sync.Mutex
	ProgressDir string // writes host-to-guest.json here (preferred)
	HTTPBase    string // optional PUT http://127.0.0.1:PORT
	RunID       string
	Operation   string
	phases      []PhaseWeight
	phaseIdx    int
	taskID      string
	taskLabel   string
	taskPct     int
	taskStatus  string
	message     string
	phaseStart  time.Time
	heldSince   time.Time // set while a side step holds the progress where it is (see Hold)
	history     progress.History
	historyPath string
	logOnce     sync.Once
}

var (
	activeMu sync.RWMutex
	active   *Publisher
)

// SetActive installs the process-wide publisher used by apply/automate hooks.
func SetActive(p *Publisher) {
	activeMu.Lock()
	active = p
	activeMu.Unlock()
}

// ClearActive clears the process-wide publisher.
func ClearActive() { SetActive(nil) }

// Active returns the process-wide publisher (may be nil).
func Active() *Publisher {
	activeMu.RLock()
	defer activeMu.RUnlock()
	return active
}

// New creates a publisher for one project-up / apply run.
func New(runID, operation, progressDir, httpBase string) *Publisher {
	op := strings.TrimSpace(operation)
	if op == "" {
		op = progress.OperationApplyGuest
	}
	p := &Publisher{
		ProgressDir: strings.TrimSpace(progressDir),
		HTTPBase:    strings.TrimRight(strings.TrimSpace(httpBase), "/"),
		RunID:       strings.TrimSpace(runID),
		Operation:   op,
		phases:      PhasesForOperation(op),
		taskStatus:  progress.TaskStatusRunning,
	}
	if p.RunID == "" {
		p.RunID = fmt.Sprintf("deploy-%d", time.Now().Unix())
	}
	if dir := strings.TrimSpace(progressDir); dir != "" {
		p.historyPath = filepath.Join(filepath.Dir(dir), "step-durations.json")
		p.history = loadHistory(p.historyPath)
	}
	return p
}

// NoteDuration records a successful learned duration (a guest package or a phase).
func NoteDuration(id string, d time.Duration) {
	NoteResult(id, d, true)
}

// NoteResult records one real execution. ok is false when the step ran and failed.
func NoteResult(id string, d time.Duration, ok bool) {
	if p := Active(); p != nil {
		p.noteResult(id, d, ok)
	}
}

func (p *Publisher) noteResult(id string, d time.Duration, ok bool) {
	if p == nil || id == "" || d < time.Second {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.history.AddResult(id, d, time.Now(), ok)
	p.saveHistoryLocked()
}

// ImportGuestHistory merges the guest step-durations file into the host history.
// The same file can be imported after every step; a run already stored is skipped.
func ImportGuestHistory(raw []byte) {
	p := Active()
	if p == nil || len(raw) == 0 {
		return
	}
	var guest progress.History
	if json.Unmarshal(raw, &guest) != nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.history.Merge(guest)
	p.saveHistoryLocked()
}

// BeginPhase marks phaseID as current (0% within phase) and publishes.
func (p *Publisher) BeginPhase(phaseID, message string) {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	idx := p.indexOf(phaseID)
	if idx < 0 || idx < p.phaseIdx {
		// A phase this operation does not have, or one that is already behind us
		// (a restart after the software install): show it without moving back.
		p.holdLocked(phaseID, message)
		p.publishLocked()
		return
	}
	p.endHoldLocked()
	same := !p.phaseStart.IsZero() && idx == p.phaseIdx && idx >= 0 && idx < len(p.phases) && p.phases[idx].ID == phaseID
	if !same {
		p.finishPhaseLocked(true)
		p.phaseStart = time.Now()
		p.taskPct = 0
		p.taskStatus = progress.TaskStatusRunning
	}
	p.phaseIdx = idx
	p.taskID = phaseID
	p.taskLabel = phaseID
	p.message = message
	p.publishLocked()
}

// Hold shows a side step (label, message) as waiting without moving the
// progress: phase and percentages stay where they are until the next phase,
// task update or end of the run. Use it for work that belongs to no phase of
// its own, such as saving the VM after the software install. TickWait changes
// only the message while a hold lasts, and the held time does not count as
// time of the phase.
func (p *Publisher) Hold(label, message string) {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.holdLocked(label, message)
	p.publishLocked()
}

func (p *Publisher) holdLocked(label, message string) {
	if p.heldSince.IsZero() {
		p.heldSince = time.Now()
	}
	if label != "" {
		p.taskLabel = label
	}
	p.taskStatus = progress.TaskStatusWaiting
	if message != "" {
		p.message = message
	}
}

// endHoldLocked ends a hold and takes its time out of the running phase.
func (p *Publisher) endHoldLocked() {
	if p.heldSince.IsZero() {
		return
	}
	if !p.phaseStart.IsZero() {
		p.phaseStart = p.phaseStart.Add(time.Since(p.heldSince))
	}
	p.heldSince = time.Time{}
}

// phaseElapsedLocked is the time spent in the running phase, holds left out.
func (p *Publisher) phaseElapsedLocked() time.Duration {
	if p.phaseStart.IsZero() {
		return 0
	}
	if !p.heldSince.IsZero() {
		return p.heldSince.Sub(p.phaseStart)
	}
	return time.Since(p.phaseStart)
}

// SetTask updates the current task label/id and optional percent.
func (p *Publisher) SetTask(taskID, label string, taskPct int, status, message string) {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.endHoldLocked()
	if taskID != "" {
		p.taskID = taskID
	}
	if label != "" {
		p.taskLabel = label
	}
	p.taskPct = progress.ClampPct(taskPct)
	if status != "" {
		p.taskStatus = status
	}
	if message != "" {
		p.message = message
	}
	p.publishLocked()
}

// SetTaskPct updates only the in-phase task percent.
func (p *Publisher) SetTaskPct(taskPct int, message string) {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.endHoldLocked()
	p.taskPct = progress.ClampPct(taskPct)
	if message != "" {
		p.message = message
	}
	if p.taskStatus == "" {
		p.taskStatus = progress.TaskStatusRunning
	}
	p.publishLocked()
}

// TickWait advances task percent from elapsed/budget and marks waiting.
func (p *Publisher) TickWait(elapsed, budget time.Duration, message string) {
	if p == nil {
		return
	}
	pct := 0
	if budget > 0 {
		pct = int((elapsed * 100) / budget)
	}
	if pct > 95 {
		pct = 95 // leave headroom until phase completes
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.heldSince.IsZero() {
		p.taskPct = progress.ClampPct(pct)
	}
	p.taskStatus = progress.TaskStatusWaiting
	if message != "" {
		p.message = message
	}
	p.publishLocked()
}

// Complete marks the deploy finished at 100% with task_status=ok.
// ETA is cleared (phase clock stopped) so the guest tray never shows
// "deploy about … left" after success.
func (p *Publisher) Complete(message string) {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.endHoldLocked()
	p.finishPhaseLocked(true)
	if len(p.phases) > 0 {
		p.phaseIdx = len(p.phases) - 1
	}
	p.taskID = "verify"
	p.taskLabel = "verify"
	p.taskPct = 100
	p.taskStatus = progress.TaskStatusOK
	if message != "" {
		p.message = message
	} else {
		p.message = "deploy complete"
	}
	p.publishLocked()
}

// Fail marks the deploy failed with task_status=error.
// Overall percent is left at the current estimate; ETA is cleared.
func (p *Publisher) Fail(message string) {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.endHoldLocked()
	p.finishPhaseLocked(false)
	p.taskStatus = progress.TaskStatusError
	if message != "" {
		p.message = message
	}
	p.publishLocked()
}

// Snapshot returns the current DeployProgress without publishing.
func (p *Publisher) Snapshot() progress.DeployProgress {
	if p == nil {
		return progress.DeployProgress{}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.snapshotLocked()
}

func (p *Publisher) indexOf(id string) int {
	for i, ph := range p.phases {
		if ph.ID == id {
			return i
		}
	}
	return -1
}

func (p *Publisher) snapshotLocked() progress.DeployProgress {
	phaseID := ""
	if p.phaseIdx >= 0 && p.phaseIdx < len(p.phases) {
		phaseID = p.phases[p.phaseIdx].ID
	}
	overall := overallPct(p.phases, p.phaseIdx, p.taskPct)
	elapsed, eta := p.timingLocked(phaseID)
	return progress.DeployProgress{
		Schema:         progress.DeployProgressSchema,
		RunID:          p.RunID,
		Operation:      p.Operation,
		Phase:          phaseID,
		PhaseIndex:     p.phaseIdx,
		PhaseCount:     len(p.phases),
		OverallPct:     overall,
		TaskID:         p.taskID,
		TaskLabel:      firstNonEmpty(p.taskLabel, p.taskID),
		TaskPct:        progress.ClampPct(p.taskPct),
		TaskStatus:     firstNonEmpty(p.taskStatus, progress.TaskStatusRunning),
		Message:        p.message,
		ElapsedSeconds: elapsed,
		ETASeconds:     eta,
		UpdatedAt:      progress.NowRFC3339(),
	}
}

func (p *Publisher) timingLocked(phaseID string) (elapsedSec, etaSec int) {
	if p.phaseStart.IsZero() || phaseID == "" {
		return 0, 0
	}
	elapsed := p.phaseElapsedLocked()
	pending := make([]string, 0, len(p.phases))
	for i := p.phaseIdx + 1; i < len(p.phases); i++ {
		pending = append(pending, "phase:"+p.phases[i].ID)
	}
	rem, known := progress.PlanRemaining(p.history, "phase:"+phaseID, elapsed, pending)
	if known == 0 {
		return int(elapsed.Seconds()), 0
	}
	return int(elapsed.Seconds()), int(rem.Seconds())
}

func (p *Publisher) finishPhaseLocked(ok bool) {
	if p.phaseStart.IsZero() || p.phaseIdx < 0 || p.phaseIdx >= len(p.phases) {
		return
	}
	d := time.Since(p.phaseStart)
	p.phaseStart = time.Time{}
	if d < time.Second {
		return
	}
	p.history.AddResult("phase:"+p.phases[p.phaseIdx].ID, d, time.Now(), ok)
	p.saveHistoryLocked()
}

func (p *Publisher) saveHistoryLocked() {
	if p.historyPath == "" {
		return
	}
	raw, err := json.MarshalIndent(p.history, "", "  ")
	if err != nil {
		return
	}
	if err := os.MkdirAll(filepath.Dir(p.historyPath), 0o755); err != nil {
		return
	}
	tmp := p.historyPath + ".tmp"
	if err := os.WriteFile(tmp, append(raw, '\n'), 0o644); err != nil {
		return
	}
	_ = os.Rename(tmp, p.historyPath)
}

func loadHistory(path string) progress.History {
	raw, err := os.ReadFile(path)
	if err != nil {
		return progress.History{}
	}
	var h progress.History
	if json.Unmarshal(raw, &h) != nil {
		return progress.History{}
	}
	return h
}

// PackagePhasePercent is progress across the guest-package sequence.
// ok is false when no package in that sequence has a learned duration yet.
func PackagePhasePercent(done []string, current string, elapsed time.Duration, pending []string) (int, bool) {
	p := Active()
	if p == nil {
		return 0, false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return progress.PackagePhasePercent(p.history, done, current, elapsed, pending)
}

// PercentFromHistory maps elapsed time onto 0..95 using the learned duration.
// ok is false when this id has no samples; callers keep their own percent.
func PercentFromHistory(id string, elapsed time.Duration) (pct int, ok bool) {
	p := Active()
	if p == nil {
		return 0, false
	}
	p.mu.Lock()
	avg, known := p.history.Median(id)
	p.mu.Unlock()
	if !known || avg <= 0 {
		return 0, false
	}
	pct = int(elapsed * 100 / avg)
	if pct > 95 {
		pct = 95
	}
	if pct < 0 {
		pct = 0
	}
	return pct, true
}

func overallPct(phases []PhaseWeight, idx, taskPct int) int {
	if len(phases) == 0 {
		return progress.ClampPct(taskPct)
	}
	if idx < 0 {
		idx = 0
	}
	if idx >= len(phases) {
		return 100
	}
	done := 0
	for i := 0; i < idx; i++ {
		done += phases[i].Weight
	}
	frac := progress.ClampPct(taskPct)
	cur := (phases[idx].Weight * frac) / 100
	return progress.ClampPct(done + cur)
}

func (p *Publisher) publishLocked() {
	dp := p.snapshotLocked()
	raw, err := json.MarshalIndent(dp, "", "  ")
	if err != nil {
		return
	}
	raw = append(raw, '\n')
	wrote := false
	if p.ProgressDir != "" {
		dest := filepath.Join(p.ProgressDir, "host-to-guest.json")
		if err := atomicWrite(dest, raw); err != nil {
			p.logPublishErr(err)
		} else {
			wrote = true
		}
	}
	if p.HTTPBase != "" {
		url := p.HTTPBase + "/fenpod/progress/host-to-guest"
		req, err := http.NewRequest(http.MethodPut, url, bytes.NewReader(raw))
		if err == nil {
			req.Header.Set("Content-Type", "application/json")
			client := &http.Client{Timeout: 3 * time.Second}
			resp, err := client.Do(req)
			if err != nil {
				p.logPublishErr(err)
			} else {
				_ = resp.Body.Close()
				if resp.StatusCode >= 200 && resp.StatusCode < 300 {
					wrote = true
				} else {
					p.logPublishErr(fmt.Errorf("HTTP %d", resp.StatusCode))
				}
			}
		}
	}
	_ = wrote
}

func (p *Publisher) logPublishErr(err error) {
	p.logOnce.Do(func() {
		fmt.Fprintf(os.Stderr, "deployprogress: publish failed (further errors suppressed): %v\n", err)
	})
}

func atomicWrite(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}
