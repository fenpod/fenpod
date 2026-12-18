package progress

import (
	"net/http"
	"strings"
	"sync"
	"time"

	coreprogress "github.com/fenpod/fenpod/packages/fenpod-core/progress"
)

const schemaVersion = coreprogress.SchemaVersion

// Status matches orchestrator ProgressEvent.status values.
type Status = coreprogress.Status

const (
	StatusRunning = coreprogress.StatusRunning
	StatusOK      = coreprogress.StatusOK
	StatusError   = coreprogress.StatusError
	StatusSkipped = coreprogress.StatusSkipped
)

// Event is one guest→host progress line (artifact HTTP + local JSONL mirror).
type Event = coreprogress.Event

// Config drives local paths and artifact HTTP endpoints.
type Config struct {
	Workdir          string
	ArtifactHTTPBase string
	ProgressURL      string
}

// Reporter mirrors PowerShell Write-FenpodProgress.ps1 behavior.
type Reporter struct {
	cfg        Config
	runID      string
	step       int
	total      int
	packageID  string
	provider   string
	phase      string
	postURL    string
	hostGetURL string
	jsonlPaths []string
	humanLog   string
	errorLog   string
	client     *http.Client
	mu         sync.Mutex
	emitMu     sync.Mutex
	emitting   bool
	lastKey    string
	seq        int
}

func NewReporter(cfg Config, env map[string]string) *Reporter {
	r := &Reporter{
		cfg:    cfg,
		client: &http.Client{Timeout: 15 * time.Second},
	}
	r.applyEnv(env)
	r.initPaths()
	return r
}

func (r *Reporter) RunID() string { return r.runID }

func (r *Reporter) PackageID() string { return r.packageID }

func (r *Reporter) Enabled() bool {
	return r != nil && r.runID != ""
}

func (r *Reporter) Send(status Status, message string) error {
	if !r.Enabled() {
		return nil
	}
	r.mu.Lock()
	step, total := r.step, r.total
	r.mu.Unlock()
	ev := Event{
		Schema:    schemaVersion,
		Seq:       r.nextSeq(),
		RunID:     r.runID,
		TS:        time.Now().UTC().Format(time.RFC3339Nano),
		Phase:     r.phase,
		Step:      step,
		Total:     total,
		PackageID: r.packageID,
		Provider:  r.provider,
		Status:    status,
		Message:   message,
	}
	return r.emit(ev)
}

func (r *Reporter) SendPercent(percent int, message string) error {
	if !r.Enabled() || r.total <= 0 {
		return r.Send(StatusRunning, message)
	}
	step := (r.total * percent) / 100
	if step < 0 {
		step = 0
	}
	if step > r.total {
		step = r.total
	}
	r.mu.Lock()
	prev := r.step
	r.step = step
	r.mu.Unlock()
	err := r.Send(StatusRunning, message)
	r.mu.Lock()
	r.step = prev
	r.mu.Unlock()
	return err
}

// SetStep updates the current step/total for catalog plan progress (1-based step).
func (r *Reporter) SetStep(step, total int) {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if total > 0 {
		r.total = total
	}
	if step < 0 {
		step = 0
	}
	if r.total > 0 && step > r.total {
		step = r.total
	}
	r.step = step
}

func (r *Reporter) HandleStdoutLine(line string) {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" || looksLikeProgressJSON(trimmed) {
		return
	}
	if pct, msg, ok := ParseMarker(trimmed); ok {
		if pct < 0 {
			_ = r.Send(StatusRunning, msg)
			return
		}
		_ = r.SendPercent(pct, msg)
	}
}
