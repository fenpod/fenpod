package observability

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/fenpod/fenpod/packages/fenpod/internal/agent"
	"github.com/fenpod/fenpod/packages/fenpod/internal/guestlogs"
	"github.com/fenpod/fenpod/packages/fenpod/internal/project"
)

// GuestFeedbackResult is the outcome of pulling guest log tails after a failure.
type GuestFeedbackResult struct {
	OK             bool              `json:"ok"`
	DiagnosticPath string            `json:"diagnostic_path,omitempty"`
	Sections       map[string]string `json:"sections,omitempty"`
	Warnings       []string          `json:"warnings,omitempty"`
}

func diagnosticsDisabled() bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv("FENPOD_GUEST_DIAGNOSTICS")))
	return v == "0" || v == "false" || v == "no" || v == "off"
}

func guestLogTailLines() int {
	raw := strings.TrimSpace(os.Getenv("FENPOD_GUEST_LOG_TAIL_LINES"))
	if raw == "" {
		return 48
	}
	n := 0
	for _, c := range raw {
		if c < '0' || c > '9' {
			return 48
		}
		n = n*10 + int(c-'0')
	}
	if n < 8 {
		return 8
	}
	if n > 200 {
		return 200
	}
	return n
}

func readHostProgressTail(proj *project.Project) string {
	if proj == nil {
		return ""
	}
	path := filepath.Join(proj.WorkspaceRoot, ".fenpod", "progress", GuestToHostJSONL)
	raw, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return guestlogs.TailText(string(raw), guestLogTailLines())
}

// EmitGuestFailureDiagnostics pulls guest log tails via the agent and persists a bundle
// (Python guest_feedback parity for catalog apply failures).
func EmitGuestFailureDiagnostics(title string, client *agent.Client, vmDir string, proj *project.Project, harnessRoot string) GuestFeedbackResult {
	res := GuestFeedbackResult{Sections: map[string]string{}}
	if diagnosticsDisabled() {
		res.Warnings = append(res.Warnings, "guest diagnostics disabled (FENPOD_GUEST_DIAGNOSTICS=0)")
		return res
	}
	fetch := guestlogs.Fetch(guestlogs.Options{
		Client: client,
		VMDir:  vmDir,
		All:    true,
		Lines:  guestLogTailLines(),
	})
	if fetch.OK && strings.TrimSpace(fetch.Text) != "" {
		res.Sections["guest-logs"] = fetch.Text
	} else {
		res.Warnings = append(res.Warnings, fetch.Errors...)
		if len(fetch.Errors) == 0 {
			res.Warnings = append(res.Warnings, "no guest log content via agent")
		}
	}
	if hostTail := readHostProgressTail(proj); hostTail != "" {
		res.Sections["host-progress"] = hostTail
	}
	if len(res.Sections) == 0 {
		res.Warnings = append(res.Warnings,
			"No guest logs could be read. Check fenpod-agent, VM login, and SetupComplete.")
		return res
	}
	hr := harnessRoot
	if hr == "" && proj != nil {
		hr = proj.HarnessRoot
	}
	if proj == nil {
		res.OK = true
		return res
	}
	path, err := PersistDiagnosticBundle(proj, hr, title, 1, res.Sections)
	if err != nil {
		res.Warnings = append(res.Warnings, err.Error())
		return res
	}
	res.OK = true
	res.DiagnosticPath = path
	return res
}

// FormatGuestFeedbackHints returns short stderr lines after EmitGuestFailureDiagnostics.
func FormatGuestFeedbackHints(fb GuestFeedbackResult) []string {
	var lines []string
	if fb.DiagnosticPath != "" {
		lines = append(lines, "Diagnostics saved: "+fb.DiagnosticPath)
	}
	for _, w := range fb.Warnings {
		if strings.TrimSpace(w) != "" {
			lines = append(lines, "  • "+w)
		}
	}
	if len(lines) == 0 && fb.OK {
		lines = append(lines, fmt.Sprintf("Guest diagnostics captured (%d section(s))", len(fb.Sections)))
	}
	return lines
}
