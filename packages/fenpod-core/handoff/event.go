package handoff

// SchemaVersion is the guest→host install-handoff JSON schema.
const SchemaVersion = 1

// GuestToHostPath is the artifact HTTP path the guest POSTs to.
const GuestToHostPath = "/fenpod/install-handoff/guest-to-host"

// Event is the guest→host install handoff signal (artifact HTTP).
type Event struct {
	Schema     int    `json:"schema"`
	Event      string `json:"event"`
	SetupPhase string `json:"setupPhase"`
	Hint       string `json:"hint"`
	TS         string `json:"ts"`
	VMHint     string `json:"vmHint,omitempty"`
}
