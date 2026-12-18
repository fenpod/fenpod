package setup

import (
	"encoding/json"
	"strings"
	"time"

	corehandoff "github.com/fenpod/fenpod/packages/fenpod-core/handoff"
	coreprogress "github.com/fenpod/fenpod/packages/fenpod-core/progress"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/httputil"
)

const (
	handoffRunID = "fenpod-install-handoff"
	handoffPhase = "install-handoff"
)

// HandoffEvent is guest→host install handoff signal (artifact HTTP).
type HandoffEvent = corehandoff.Event

// PostHandoffEvent POSTs to artifact HTTP install-handoff endpoint.
func PostHandoffEvent(baseURL, event string, st Status, vmHint string) error {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		return nil
	}
	url := base + corehandoff.GuestToHostPath
	payload := HandoffEvent{
		Schema:     corehandoff.SchemaVersion,
		Event:      event,
		SetupPhase: st.SetupPhase,
		Hint:       st.InstallHandoffHint,
		TS:         time.Now().UTC().Format(time.RFC3339Nano),
		VMHint:     vmHint,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	return httputil.PostJSON(url, body, 10*time.Second)
}

// PostPhaseProgress emits a progress line for setup visibility.
func PostPhaseProgress(progressURL, message, status string, seq int) error {
	url := strings.TrimSpace(progressURL)
	if url == "" {
		return nil
	}
	ev := coreprogress.Event{
		Schema:    coreprogress.SchemaVersion,
		Seq:       seq,
		RunID:     handoffRunID,
		TS:        time.Now().UTC().Format(time.RFC3339Nano),
		Phase:     handoffPhase,
		Step:      seq,
		Total:     0,
		PackageID: "setup",
		Provider:  "agent",
		Status:    coreprogress.StatusFromProvider(status),
		Message:   message,
	}
	body, err := json.Marshal(ev)
	if err != nil {
		return err
	}
	return httputil.PostJSON(url, body, 10*time.Second)
}
