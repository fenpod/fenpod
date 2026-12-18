package agent_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/agent"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/taskhistory"
)

func testServerWorkdir(t *testing.T) (*httptest.Server, string, string) {
	t.Helper()
	dir := t.TempDir()
	tokenPath := filepath.Join(dir, "token.txt")
	if err := os.WriteFile(tokenPath, []byte("test-token-secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := agent.DefaultConfig()
	cfg.Profile = "setup"
	cfg.Workdir = filepath.Join(dir, "work")
	cfg.TokenFile = tokenPath
	cfg.Listen = "127.0.0.1:0"
	cfg.RawExecEnabled = true
	cfg.ProgressURL = ""
	cfg.ArtifactHTTPBase = ""
	srv, err := agent.NewServer(cfg, "test-token-secret")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = srv.Close() })
	ts := httptest.NewServer(srv.Handler())
	return ts, ts.URL, cfg.Workdir
}

func testServer(t *testing.T) (*httptest.Server, string, string) {
	ts, base, workdir := testServerWorkdir(t)
	return ts, base, workdir
}

func authHeader(token string) string {
	return "Bearer " + token
}

func TestHealthUnauthenticated(t *testing.T) {
	ts, base, _ := testServer(t)
	defer ts.Close()

	resp, err := http.Get(base + "/v1/health")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d", resp.StatusCode)
	}
	var body map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body["status"] != "ok" {
		t.Fatalf("unexpected body: %#v", body)
	}
	if body["protocols"] == nil {
		t.Fatalf("expected protocols in health: %#v", body)
	}
}

func TestAuthRejection(t *testing.T) {
	ts, base, _ := testServer(t)
	defer ts.Close()

	req, _ := http.NewRequest(http.MethodGet, base+"/v1/info", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", resp.StatusCode)
	}

	req, _ = http.NewRequest(http.MethodGet, base+"/v1/info", nil)
	req.Header.Set("Authorization", authHeader("wrong-token"))
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for bad token, got %d", resp.StatusCode)
	}
}

func TestFileAPI(t *testing.T) {
	ts, base, _ := testServer(t)
	defer ts.Close()
	token := "test-token-secret"

	putBody := []byte("hello fenpod")
	req, _ := http.NewRequest(http.MethodPut, base+"/v1/files/subdir/test.txt", bytes.NewReader(putBody))
	req.Header.Set("Authorization", authHeader(token))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("put status %d", resp.StatusCode)
	}

	req, _ = http.NewRequest(http.MethodGet, base+"/v1/files/subdir/test.txt", nil)
	req.Header.Set("Authorization", authHeader(token))
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("get status %d", resp.StatusCode)
	}
	got, _ := io.ReadAll(resp.Body)
	if string(got) != string(putBody) {
		t.Fatalf("got %q want %q", got, putBody)
	}

	req, _ = http.NewRequest(http.MethodDelete, base+"/v1/files/subdir/test.txt", nil)
	req.Header.Set("Authorization", authHeader(token))
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("delete status %d", resp.StatusCode)
	}

}

func TestListLogsAuthenticated(t *testing.T) {
	ts, base, _ := testServer(t)
	defer ts.Close()
	token := "test-token-secret"

	req, _ := http.NewRequest(http.MethodGet, base+"/v1/logs", nil)
	req.Header.Set("Authorization", authHeader(token))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d", resp.StatusCode)
	}
}

func TestCreateJobWithProgressEnv(t *testing.T) {
	ts, base, _ := testServer(t)
	defer ts.Close()
	token := "test-token-secret"

	cmd := []string{"cmd.exe", "/c", "echo", "ok"}
	if runtime.GOOS != "windows" {
		cmd = []string{"sh", "-c", "echo ok"}
	}
	body := map[string]any{
		"command": cmd,
		"env": map[string]string{
			"FENPOD_PROGRESS_RUN_ID":     "run-env-test",
			"FENPOD_PROGRESS_STEP":       "1",
			"FENPOD_PROGRESS_TOTAL":      "3",
			"FENPOD_PROGRESS_PACKAGE_ID": "probe",
			"FENPOD_PROGRESS_PROVIDER":   "agent",
		},
	}
	raw, _ := json.Marshal(body)
	req, _ := http.NewRequest(http.MethodPost, base+"/v1/jobs", bytes.NewReader(raw))
	req.Header.Set("Authorization", authHeader(token))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("status %d", resp.StatusCode)
	}
	var job struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&job); err != nil {
		t.Fatal(err)
	}
	// Polls return as soon as the job completes; cold Windows runners can take >2s to spawn cmd.exe.
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		poll, _ := http.NewRequest(http.MethodGet, base+"/v1/jobs/"+job.ID, nil)
		poll.Header.Set("Authorization", authHeader(token))
		got, err := http.DefaultClient.Do(poll)
		if err != nil {
			t.Fatal(err)
		}
		var status struct {
			Status string `json:"status"`
		}
		_ = json.NewDecoder(got.Body).Decode(&status)
		got.Body.Close()
		if status.Status == "complete" {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("job did not complete")
}

func TestCreateJobForbiddenWhenRawExecDisabled(t *testing.T) {
	dir := t.TempDir()
	tokenPath := filepath.Join(dir, "token.txt")
	if err := os.WriteFile(tokenPath, []byte("test-token-secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := agent.DefaultConfig()
	cfg.Workdir = filepath.Join(dir, "work")
	cfg.TokenFile = tokenPath
	cfg.Listen = "127.0.0.1:0"
	cfg.RawExecEnabled = false
	srv, err := agent.NewServer(cfg, "test-token-secret")
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	body, _ := json.Marshal(map[string]any{"command": []string{"echo", "hi"}})
	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/v1/jobs", bytes.NewReader(body))
	req.Header.Set("Authorization", authHeader("test-token-secret"))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", resp.StatusCode)
	}
}

func TestCreateJobForbiddenInRuntimeProfile(t *testing.T) {
	dir := t.TempDir()
	tokenPath := filepath.Join(dir, "token.txt")
	if err := os.WriteFile(tokenPath, []byte("test-token-secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := agent.DefaultConfig()
	cfg.Workdir = filepath.Join(dir, "work")
	cfg.TokenFile = tokenPath
	cfg.Listen = "127.0.0.1:0"
	cfg.Profile = "runtime"
	cfg.RawExecEnabled = true
	srv, err := agent.NewServer(cfg, "test-token-secret")
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	body, _ := json.Marshal(map[string]any{"command": []string{"echo", "hi"}})
	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/v1/jobs", bytes.NewReader(body))
	req.Header.Set("Authorization", authHeader("test-token-secret"))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 in runtime profile, got %d", resp.StatusCode)
	}
}
func TestStalePersistedJobGET(t *testing.T) {
	ts, base, workdir := testServer(t)
	defer ts.Close()
	importPath := filepath.Join(workdir, "logs", "task-history.jsonl")
	_ = os.MkdirAll(filepath.Dir(importPath), 0o755)
	line := `{"ts":"2026-06-13T10:00:00Z","job_id":"job-186","task_type":"fenpod.guest-script","status":"running","exit_code":-1}`
	if err := os.WriteFile(importPath, []byte(line+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	req, _ := http.NewRequest(http.MethodGet, base+"/v1/jobs/job-186", nil)
	req.Header.Set("Authorization", authHeader("test-token-secret"))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d", resp.StatusCode)
	}
	var body map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body["status"] != "failed" {
		t.Fatalf("status=%v", body["status"])
	}
	if body["exitCode"] != float64(-1) {
		t.Fatalf("exitCode=%v", body["exitCode"])
	}
	if body["error"] != taskhistory.StaleInFlightError {
		t.Fatalf("error=%v", body["error"])
	}
}
