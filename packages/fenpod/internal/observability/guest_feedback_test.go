package observability

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fenpod/fenpod/packages/fenpod/internal/agent"
	"github.com/fenpod/fenpod/packages/fenpod/internal/project"
)

func TestEmitGuestFailureDiagnosticsDisabled(t *testing.T) {
	t.Setenv("FENPOD_GUEST_DIAGNOSTICS", "0")
	fb := EmitGuestFailureDiagnostics("x", nil, "", nil, "")
	if fb.OK || len(fb.Warnings) == 0 {
		t.Fatalf("%+v", fb)
	}
}

func TestEmitGuestFailureDiagnosticsPersists(t *testing.T) {
	t.Setenv("FENPOD_GUEST_DIAGNOSTICS", "1")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/v1/files/") {
			w.Header().Set("Content-Type", "application/octet-stream")
			_, _ = w.Write([]byte("log line one\nlog line two\n"))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(srv.Close)

	ws := t.TempDir()
	harness := t.TempDir()
	_ = os.MkdirAll(filepath.Join(ws, ".fenpod", "progress"), 0o755)
	_ = os.WriteFile(filepath.Join(ws, ".fenpod", "progress", GuestToHostJSONL), []byte("{\"step\":1}\n"), 0o644)
	proj := &project.Project{WorkspaceRoot: ws, HarnessRoot: harness}
	c := agent.Client{BaseURL: srv.URL}
	fb := EmitGuestFailureDiagnostics("catalog apply", &c, "", proj, harness)
	if !fb.OK || fb.DiagnosticPath == "" {
		t.Fatalf("%+v", fb)
	}
	if _, err := os.Stat(fb.DiagnosticPath); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(fb.DiagnosticPath)
	if !strings.Contains(string(raw), "guest-logs") && !strings.Contains(string(raw), "host-progress") {
		t.Fatalf("bundle missing sections: %s", raw)
	}
}

func TestFormatGuestFeedbackHints(t *testing.T) {
	lines := FormatGuestFeedbackHints(GuestFeedbackResult{
		OK: true, DiagnosticPath: "/tmp/latest.log", Warnings: []string{"note"},
	})
	blob := strings.Join(lines, "\n")
	if !strings.Contains(blob, "/tmp/latest.log") || !strings.Contains(blob, "note") {
		t.Fatal(blob)
	}
}
