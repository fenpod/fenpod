package progress

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReporterLocalMirrorAndHTTP(t *testing.T) {
	var posted []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/fenpod/progress/guest-to-host" {
			http.NotFound(w, r)
			return
		}
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		posted = append(posted, body)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "seq": body["seq"]})
	}))
	defer srv.Close()

	dir := t.TempDir()
	cfg := Config{
		Workdir:          dir,
		ArtifactHTTPBase: srv.URL,
	}
	env := map[string]string{
		"FENPOD_PROGRESS_RUN_ID":     "run-test",
		"FENPOD_PROGRESS_STEP":       "2",
		"FENPOD_PROGRESS_TOTAL":      "10",
		"FENPOD_PROGRESS_PACKAGE_ID": "webview2",
		"FENPOD_PROGRESS_PROVIDER":   "winget",
		"FENPOD_PROGRESS_PHASE":      "guest-catalog",
	}
	r := NewReporter(cfg, env)
	if err := r.Send(StatusRunning, "installing"); err != nil {
		t.Fatal(err)
	}
	if len(posted) != 1 {
		t.Fatalf("expected 1 POST, got %d", len(posted))
	}
	if posted[0]["run_id"] != "run-test" {
		t.Fatalf("run_id=%v", posted[0]["run_id"])
	}
	jsonl := filepath.Join(dir, "progress", "guest-to-host.jsonl")
	b, err := os.ReadFile(jsonl)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "webview2") {
		t.Fatalf("jsonl missing package: %q", b)
	}
}

func TestReporterParseMarker(t *testing.T) {
	dir := t.TempDir()
	r := NewReporter(Config{Workdir: dir}, map[string]string{
		"FENPOD_PROGRESS_RUN_ID": "run-1",
		"FENPOD_PROGRESS_TOTAL":  "100",
	})
	r.HandleStdoutLine(`::progress percent=25 message="step"`)
	b, err := os.ReadFile(filepath.Join(dir, "progress", "guest-to-host.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "step") {
		t.Fatalf("expected marker message in jsonl: %q", b)
	}
}

func TestReporterIgnoresEchoedProgressJSON(t *testing.T) {
	dir := t.TempDir()
	r := NewReporter(Config{Workdir: dir}, map[string]string{
		"FENPOD_PROGRESS_RUN_ID": "run-r",
		"FENPOD_PROGRESS_TOTAL":  "10",
	})
	r.HandleStdoutLine(`{"schema":1,"seq":1,"run_id":"run-r","status":"running","message":"echo"}`)
	b, err := os.ReadFile(filepath.Join(dir, "progress", "guest-to-host.jsonl"))
	if err == nil && len(b) > 0 {
		t.Fatalf("expected echoed JSON ignored, got %q", b)
	}
}

func TestReporterDedupIdenticalEvent(t *testing.T) {
	dir := t.TempDir()
	r := NewReporter(Config{Workdir: dir}, map[string]string{"FENPOD_PROGRESS_RUN_ID": "run-d"})
	_ = r.Send(StatusRunning, "same")
	_ = r.Send(StatusRunning, "same")
	b, err := os.ReadFile(filepath.Join(dir, "progress", "guest-to-host.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(b), "same") != 1 {
		t.Fatalf("expected one deduped event, got %q", b)
	}
}

func TestReadDeployProgress(t *testing.T) {
	payload := `{"schema":1,"run_id":"r1","operation":"apply-guest","phase":"guest-packages",
		"phase_index":1,"phase_count":3,"overall_percent":55,"task_percent":30,
		"task_status":"running","message":"installing","updated_at":"2026-10-14T12:00:00Z"}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "host-to-guest.json") {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(payload))
	}))
	defer srv.Close()

	r := NewReporter(Config{Workdir: t.TempDir(), ArtifactHTTPBase: srv.URL}, nil)
	dp, err := r.ReadDeployProgress()
	if err != nil {
		t.Fatal(err)
	}
	if dp == nil || dp.OverallPct != 55 || dp.TaskPct != 30 || dp.Operation != "apply-guest" {
		t.Fatalf("%+v", dp)
	}
	ev, err := r.ReadHostInstruction()
	if err != nil {
		t.Fatal(err)
	}
	if ev != nil {
		t.Fatalf("deploy snapshot must not decode as Event: %+v", ev)
	}
}

func TestReporterSetStep(t *testing.T) {
	dir := t.TempDir()
	r := NewReporter(Config{Workdir: dir}, map[string]string{"FENPOD_PROGRESS_RUN_ID": "run-s"})
	r.SetStep(2, 5)
	if err := r.Send(StatusRunning, "step2"); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, "progress", "guest-to-host.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	var ev Event
	if err := json.Unmarshal([]byte(strings.TrimSpace(string(b))), &ev); err != nil {
		t.Fatal(err)
	}
	if ev.Step != 2 || ev.Total != 5 {
		t.Fatalf("step=%d total=%d", ev.Step, ev.Total)
	}
}
