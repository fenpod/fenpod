package observability

import (
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod-core/progress"
)

const defaultHTTPCap = 80

// DeployProgressView is the host-owned overall + current-task snapshot for UI/tray.
type DeployProgressView struct {
	OverallPct     int    `json:"overallPercent"`
	TaskPct        int    `json:"taskPercent"`
	Phase          string `json:"phase,omitempty"`
	PhaseIndex     int    `json:"phaseIndex,omitempty"`
	PhaseCount     int    `json:"phaseCount,omitempty"`
	TaskLabel      string `json:"taskLabel,omitempty"`
	Message        string `json:"message,omitempty"`
	Operation      string `json:"operation,omitempty"`
	TaskStatus     string `json:"taskStatus,omitempty"`
	ElapsedSeconds int    `json:"elapsedSeconds,omitempty"`
	ETASeconds     int    `json:"etaSeconds,omitempty"`
}

type ActivityState struct {
	Active             bool                `json:"active"`
	Kind               string              `json:"kind,omitempty"`
	Summary            string              `json:"summary,omitempty"`
	Detail             string              `json:"detail,omitempty"`
	WaitingOn          string              `json:"waitingOn,omitempty"`
	LogTail            string              `json:"logTail,omitempty"`
	ElapsedSec         int                 `json:"elapsedSec,omitempty"`
	StepRemainingSec   int                 `json:"stepRemainingSec,omitempty"`
	StepRemainingKnown bool                `json:"stepRemainingKnown,omitempty"`
	StepUsualSec       int                 `json:"stepUsualSec,omitempty"`
	RemainingSec       int                 `json:"remainingSec,omitempty"`
	RemainingKnown     bool                `json:"remainingKnown,omitempty"`
	StartedAt          string              `json:"startedAt,omitempty"`
	TaskType           string              `json:"taskType,omitempty"`
	JobID              string              `json:"jobId,omitempty"`
	Progress           *DeployProgressView `json:"progress,omitempty"`
	// Step is the sub-step the activity last reported (a guest script's progress marker).
	Step string `json:"step,omitempty"`
}

type HTTPCall struct {
	TS         string `json:"ts"`
	Method     string `json:"method"`
	Path       string `json:"path"`
	Status     int    `json:"status"`
	DurationMs int64  `json:"durationMs"`
	Detail     string `json:"detail,omitempty"`
}

type Tracker struct {
	mu        sync.RWMutex
	actSeq    uint64
	current   ActivityState
	logTailAt time.Time
	httpLog   []HTTPCall
	httpCap   int
}

var defaultTracker = NewTracker(defaultHTTPCap)

func NewTracker(httpCap int) *Tracker {
	if httpCap <= 0 {
		httpCap = defaultHTTPCap
	}
	return &Tracker{httpCap: httpCap}
}

func Default() *Tracker { return defaultTracker }

func SetDefault(t *Tracker) {
	if t != nil {
		defaultTracker = t
	}
}

func (t *Tracker) Current() ActivityState {
	if t == nil {
		return ActivityState{}
	}
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.current
}

func (t *Tracker) RecentHTTP(max int) []HTTPCall {
	if t == nil {
		return nil
	}
	if max <= 0 {
		max = t.httpCap
	}
	t.mu.RLock()
	defer t.mu.RUnlock()
	if len(t.httpLog) == 0 {
		return nil
	}
	start := 0
	if len(t.httpLog) > max {
		start = len(t.httpLog) - max
	}
	out := make([]HTTPCall, len(t.httpLog[start:]))
	copy(out, t.httpLog[start:])
	return out
}

func (t *Tracker) RecordHTTP(method, path string, status int, duration time.Duration, detail string) {
	if t == nil {
		return
	}
	rec := HTTPCall{
		TS:         time.Now().UTC().Format(time.RFC3339Nano),
		Method:     method,
		Path:       path,
		Status:     status,
		DurationMs: duration.Milliseconds(),
		Detail:     detail,
	}
	t.mu.Lock()
	t.httpLog = append(t.httpLog, rec)
	if len(t.httpLog) > t.httpCap {
		t.httpLog = t.httpLog[len(t.httpLog)-t.httpCap:]
	}
	t.mu.Unlock()
}

func (t *Tracker) Begin(kind, summary, detail string) func() {
	if t == nil {
		return func() {}
	}
	id := atomic.AddUint64(&t.actSeq, 1)
	now := time.Now().UTC().Format(time.RFC3339Nano)
	t.mu.Lock()
	prevProgress := t.current.Progress
	t.current = ActivityState{Active: true, Kind: kind, Summary: summary, Detail: detail, StartedAt: now, Progress: prevProgress}
	t.logTailAt = time.Time{}
	t.mu.Unlock()
	return func() { t.end(id) }
}

func (t *Tracker) BeginTask(taskType string) func() {
	return t.Begin("task", "task:"+taskType, taskType)
}

// Annotate says what the current activity is working on (a script, a recipe, …).
func (t *Tracker) Annotate(detail string) {
	if t == nil || detail == "" {
		return
	}
	t.mu.Lock()
	if t.current.Active {
		t.current.Detail = detail
	}
	t.mu.Unlock()
}

// SetStep records the sub-step the current activity is on.
func (t *Tracker) SetStep(step string) {
	if t == nil {
		return
	}
	t.mu.Lock()
	if t.current.Active {
		t.current.Step = step
	}
	t.mu.Unlock()
}

func (t *Tracker) BeginJob(jobID, command, taskType string) func() {
	if t == nil {
		return func() {}
	}
	id := atomic.AddUint64(&t.actSeq, 1)
	now := time.Now().UTC().Format(time.RFC3339Nano)
	kind := "job"
	if taskType != "" {
		kind = "task-job"
	}
	t.mu.Lock()
	prevProgress := t.current.Progress
	t.current = ActivityState{
		Active: true, Kind: kind, Summary: command, Detail: command,
		StartedAt: now, JobID: jobID, TaskType: taskType, Progress: prevProgress,
	}
	t.logTailAt = time.Time{}
	t.mu.Unlock()
	return func() { t.end(id) }
}

func (t *Tracker) end(id uint64) {
	if t == nil {
		return
	}
	t.mu.Lock()
	if id == t.actSeq {
		t.current = ActivityState{}
	}
	t.mu.Unlock()
}

func (t *Tracker) SetWaitingOn(spec string) {
	if t == nil {
		return
	}
	t.mu.Lock()
	if t.current.Active {
		t.current.WaitingOn = spec
		if t.current.Progress != nil && t.current.Progress.TaskStatus != "error" && t.current.Progress.TaskStatus != "ok" {
			t.current.Progress.TaskStatus = "waiting"
		}
	}
	t.mu.Unlock()
}

// SetLogTail records the latest vendor-log line for the tray. It does not
// change WaitingOn, which stays the command the agent is waiting on.
func (t *Tracker) SetLogTail(line string) {
	t.SetLogTailAt(line, time.Now())
}

// SetLogTailAt publishes line only when at is at least as new as the last line.
// A vendor-log poll must not replace a stdout line that arrived later.
func (t *Tracker) SetLogTailAt(line string, at time.Time) {
	if t == nil {
		return
	}
	line = strings.TrimSpace(line)
	if line == "" || at.IsZero() {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.current.Active {
		return
	}
	if !t.logTailAt.IsZero() && at.Before(t.logTailAt) {
		return
	}
	t.current.LogTail = line
	t.logTailAt = at
}

// SetTiming publishes elapsed time, the learned remainder of this step, and the
// learned remainder of this step plus the pending steps. A known flag is false
// when that part has no sample yet.
func (t *Tracker) SetTiming(elapsed, stepLeft, stepUsual, planLeft time.Duration, stepKnown, planKnown bool) {
	if t == nil {
		return
	}
	t.mu.Lock()
	t.current.ElapsedSec = durationSeconds(elapsed)
	t.current.StepRemainingSec = durationSeconds(stepLeft)
	t.current.StepRemainingKnown = stepKnown
	t.current.StepUsualSec = durationSeconds(stepUsual)
	t.current.RemainingSec = durationSeconds(planLeft)
	t.current.RemainingKnown = planKnown
	t.mu.Unlock()
}

func durationSeconds(d time.Duration) int {
	if d < 0 {
		return 0
	}
	return int(d.Seconds())
}

// WatchStepTiming publishes elapsed and learned remainders until stop is called.
// history is the snapshot taken when the step started; stop is safe to call twice.
func WatchStepTiming(h progress.History, key string, started time.Time, pending []string) func() {
	if strings.TrimSpace(key) == "" {
		return func() {}
	}
	stop := make(chan struct{})
	var once sync.Once
	publish := func() {
		elapsed := time.Since(started)
		step, stepOK := h.Median(key)
		var stepLeft time.Duration
		if stepOK && step > elapsed {
			stepLeft = step - elapsed
		}
		plan, planN := progress.PlanRemaining(h, key, elapsed, pending)
		Default().SetTiming(elapsed, stepLeft, step, plan, stepOK, planN > 0)
	}
	publish()
	go func() {
		tick := time.NewTicker(2 * time.Second)
		defer tick.Stop()
		for {
			select {
			case <-stop:
				return
			case <-tick.C:
				publish()
			}
		}
	}()
	return func() { once.Do(func() { close(stop) }) }
}

// TimingLabel is the elapsed time and learned remainder for the status pages.
// Guest step history wins over the host phase estimate.
func (a ActivityState) TimingLabel() string {
	elapsed := a.ElapsedSec
	if elapsed == 0 && a.Progress != nil {
		elapsed = a.Progress.ElapsedSeconds
	}
	var parts []string
	if elapsed > 0 {
		parts = append(parts, "Elapsed "+formatSeconds(elapsed))
	}
	if a.StepRemainingKnown && a.StepRemainingSec == 0 && a.StepUsualSec > 0 {
		parts = append(parts, "this step is past its usual "+formatSeconds(a.StepUsualSec))
	} else if a.StepRemainingKnown {
		parts = append(parts, "this step about "+formatSeconds(a.StepRemainingSec)+" left")
	}
	if a.RemainingKnown && (!a.StepRemainingKnown || absInt(a.RemainingSec-a.StepRemainingSec) >= 30) {
		parts = append(parts, "plan about "+formatSeconds(a.RemainingSec)+" left")
	}
	if a.Progress != nil && a.Progress.ETASeconds > 0 {
		parts = append(parts, "deploy about "+formatSeconds(a.Progress.ETASeconds)+" left")
	}
	return strings.Join(parts, " · ")
}

func absInt(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

func formatSeconds(sec int) string {
	if sec < 0 {
		sec = 0
	}
	if sec < 60 {
		return fmt.Sprintf("%ds", sec)
	}
	if sec < 3600 {
		return fmt.Sprintf("%dm %02ds", sec/60, sec%60)
	}
	return fmt.Sprintf("%dh %02dm", sec/3600, (sec%3600)/60)
}

// ClearLogTail drops the vendor-log line when the installer process exits.
func (t *Tracker) ClearLogTail() {
	if t == nil {
		return
	}
	t.mu.Lock()
	t.current.LogTail = ""
	t.logTailAt = time.Time{}
	t.mu.Unlock()
}

func (t *Tracker) ClearWaitingOn() {
	if t == nil {
		return
	}
	t.mu.Lock()
	if t.current.Active {
		t.current.WaitingOn = ""
		if t.current.Progress != nil && t.current.Progress.TaskStatus == "waiting" {
			t.current.Progress.TaskStatus = "running"
		}
	}
	t.mu.Unlock()
}

// SetDeployProgress merges host-owned deploy progress into the current activity
// (or a synthetic idle activity) so /v1/info and /local/status can show bars.
// When localTaskPct >= 0 it overrides TaskPct (catalog step/total). WaitingOn
// forces TaskStatus=waiting so UI/tray show wait state even if host says running.
func (t *Tracker) SetDeployProgress(view DeployProgressView, localTaskPct int) {
	if t == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	cp := view
	if localTaskPct >= 0 {
		cp.TaskPct = localTaskPct
	}
	if t.current.WaitingOn != "" && cp.TaskStatus != "error" && cp.TaskStatus != "ok" {
		cp.TaskStatus = "waiting"
	}
	if !t.current.Active {
		t.current = ActivityState{
			Active:    true,
			Kind:      "deploy",
			Summary:   firstNonEmpty(view.TaskLabel, view.Phase, "deploy"),
			Detail:    view.Message,
			StartedAt: time.Now().UTC().Format(time.RFC3339Nano),
			Progress:  &cp,
		}
		return
	}
	t.current.Progress = &cp
	if view.Message != "" && t.current.Detail == "" {
		t.current.Detail = view.Message
	}
}

// SetLocalTaskPct updates TaskPct on the current Progress overlay (catalog Step/Total).
func (t *Tracker) SetLocalTaskPct(pct int, label string) {
	if t == nil {
		return
	}
	if pct < 0 {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.current.Progress == nil {
		t.current.Progress = &DeployProgressView{TaskPct: pct, TaskLabel: label, TaskStatus: "running"}
		if !t.current.Active {
			t.current.Active = true
			t.current.Kind = "deploy"
			t.current.Summary = firstNonEmpty(label, "deploy")
			t.current.StartedAt = time.Now().UTC().Format(time.RFC3339Nano)
		}
		return
	}
	t.current.Progress.TaskPct = pct
	if label != "" {
		t.current.Progress.TaskLabel = label
	}
}

// ClearDeployProgress drops the progress overlay when the host snapshot is gone.
func (t *Tracker) ClearDeployProgress() {
	if t == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.current.Progress != nil {
		t.current.Progress = nil
	}
	if t.current.Kind == "deploy" && t.current.TaskType == "" && t.current.JobID == "" {
		t.current = ActivityState{}
	}
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}
