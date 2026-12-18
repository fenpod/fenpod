package progress

import (
	"encoding/json"
	"fmt"
	"strings"
)

// SchemaVersion is the guest→host progress JSON schema (Python _SCHEMA_VERSION).
const SchemaVersion = 1

// Status matches orchestrator ProgressEvent.status values.
type Status string

const (
	StatusRunning Status = "running"
	StatusOK      Status = "ok"
	StatusError   Status = "error"
	StatusSkipped Status = "skipped"
)

// Event is one guest→host progress line (artifact HTTP + local JSONL mirror).
type Event struct {
	Schema    int    `json:"schema"`
	Seq       int    `json:"seq"`
	RunID     string `json:"run_id"`
	TS        string `json:"ts"`
	Phase     string `json:"phase"`
	Step      int    `json:"step"`
	Total     int    `json:"total"`
	PackageID string `json:"package_id"`
	Provider  string `json:"provider"`
	Status    Status `json:"status"`
	Message   string `json:"message"`
}

// StatusFromProvider maps catalog provider callback status strings to Status.
func StatusFromProvider(st string) Status {
	switch st {
	case "ok":
		return StatusOK
	case "error":
		return StatusError
	case "skipped":
		return StatusSkipped
	default:
		return StatusRunning
	}
}

// ParseEvent decodes one progress JSON object. seq is required (Python from_dict).
func ParseEvent(raw []byte) (Event, error) {
	var probe map[string]json.RawMessage
	if err := json.Unmarshal(raw, &probe); err != nil {
		return Event{}, err
	}
	if _, ok := probe["seq"]; !ok {
		return Event{}, fmt.Errorf("progress event missing seq")
	}
	var ev Event
	if err := json.Unmarshal(raw, &ev); err != nil {
		return Event{}, err
	}
	if ev.Schema == 0 {
		ev.Schema = SchemaVersion
	}
	return ev, nil
}

func (ev Event) Validate() error {
	if strings.TrimSpace(ev.RunID) == "" {
		return fmt.Errorf("progress payload run_id is required")
	}
	switch ev.Status {
	case StatusRunning, StatusOK, StatusError, StatusSkipped:
		return nil
	default:
		return fmt.Errorf("invalid progress status: %q", ev.Status)
	}
}
