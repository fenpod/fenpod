package observability

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestResolveGuestControlLogPathEnv(t *testing.T) {
	t.Setenv("FENPOD_GUEST_LOG_DISABLE", "1")
	if p := ResolveGuestControlLogPath(t.TempDir()); p != "" {
		t.Fatalf("expected empty when disabled, got %q", p)
	}
	t.Setenv("FENPOD_GUEST_LOG_DISABLE", "")
	explicit := filepath.Join(t.TempDir(), "custom-guest-control.log")
	t.Setenv("FENPOD_GUEST_LOG", explicit)
	if got := ResolveGuestControlLogPath(t.TempDir()); got != explicit {
		t.Fatalf("got %q want %q", got, explicit)
	}
}

func TestRecordGuestControlRunWritesAuditAndJournal(t *testing.T) {
	harness := t.TempDir()
	audit := filepath.Join(harness, "guest-control.log")
	t.Setenv("FENPOD_GUEST_LOG_DISABLE", "")
	t.Setenv("FENPOD_GUEST_LOG", audit)

	RecordGuestControlRun(harness, GuestControlRun{
		Title:      "test-script",
		ReturnCode: 0,
		Stdout:     "installed ok",
		Context:    "catalog",
	})

	raw, err := os.ReadFile(audit)
	if err != nil {
		t.Fatal(err)
	}
	var auditRow map[string]any
	if err := json.Unmarshal(raw[:len(raw)-1], &auditRow); err != nil {
		t.Fatal(err)
	}
	if auditRow["kind"] != "guestcontrol" || auditRow["returncode"].(float64) != 0 {
		t.Fatalf("%v", auditRow)
	}

	journal := ResolveGuestRunsLogPath(harness)
	if journal == "" || !strings.HasSuffix(journal, "guest-runs.ndjsonl") {
		t.Fatalf("journal path: %q", journal)
	}
	jraw, err := os.ReadFile(journal)
	if err != nil {
		t.Fatal(err)
	}
	var row map[string]any
	if err := json.Unmarshal(jraw[:len(jraw)-1], &row); err != nil {
		t.Fatal(err)
	}
	if row["kind"] != "guest_run" || row["returncode"].(float64) != 0 {
		t.Fatalf("%v", row)
	}
	snip, _ := row["stdout_snip"].(string)
	if !strings.Contains(snip, "installed") {
		t.Fatalf("stdout_snip=%q", snip)
	}
	ui := ResolveUILogPath(harness)
	uiRaw, err := os.ReadFile(ui)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(uiRaw), "test-script") || !strings.Contains(string(uiRaw), "exit 0") {
		t.Fatalf("ui.log missing summary: %s", uiRaw)
	}
}
