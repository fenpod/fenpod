package agent_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/agent"

	"os"
	"path/filepath"
)

func TestReady503UntilBootstrapMarkers(t *testing.T) {
	ts, base, _ := testServer(t)
	defer ts.Close()
	token := "test-token-secret"

	req, _ := http.NewRequest(http.MethodGet, base+"/v1/ready", nil)
	req.Header.Set("Authorization", authHeader(token))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 before bootstrap, got %d", resp.StatusCode)
	}
	var body map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body["ready"] != false {
		t.Fatalf("body: %#v", body)
	}
	if _, ok := body["setupPhase"]; !ok {
		t.Fatalf("missing setupPhase: %#v", body)
	}
}

func TestInfoIncludesSetupPhase(t *testing.T) {
	ts, base, _ := testServer(t)
	defer ts.Close()
	req, _ := http.NewRequest(http.MethodGet, base+"/v1/info", nil)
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
	if _, ok := body["setupPhase"]; !ok {
		t.Fatalf("missing setupPhase: %#v", body)
	}
	if _, ok := body["installHandoffHint"]; !ok {
		t.Fatalf("missing installHandoffHint: %#v", body)
	}
}
func TestReady503WhenBootstrapCompleteButServiceDown(t *testing.T) {
	dir := t.TempDir()
	tokenPath := filepath.Join(dir, "token.txt")
	if err := os.WriteFile(tokenPath, []byte("test-token-secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	workdir := filepath.Join(dir, "work")
	if err := os.MkdirAll(workdir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workdir, "ready.json"), []byte(`{"ready":true}`), 0o644); err != nil {
		t.Fatal(err)
	}
	setupLog := filepath.Join(dir, "setupcomplete.log")
	if err := os.WriteFile(setupLog, []byte("fenpod-setupcomplete ok\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FENPOD_AGENT_SETUPCOMPLETE_LOG", setupLog)

	cfg := agent.DefaultConfig()
	cfg.Workdir = workdir
	cfg.TokenFile = tokenPath
	cfg.Profile = "runtime"
	cfg.Listen = "127.0.0.1:0"
	srv, err := agent.NewServer(cfg, "test-token-secret")
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/v1/ready", nil)
	req.Header.Set("Authorization", authHeader("test-token-secret"))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 when service not running, got %d", resp.StatusCode)
	}
}

func TestReady200OnSetupProfileWithMarkers(t *testing.T) {
	dir := t.TempDir()
	tokenPath := filepath.Join(dir, "token.txt")
	if err := os.WriteFile(tokenPath, []byte("test-token-secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	workdir := filepath.Join(dir, "work")
	if err := os.MkdirAll(workdir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workdir, "ready.json"), []byte(`{"ready":true}`), 0o644); err != nil {
		t.Fatal(err)
	}
	setupLog := filepath.Join(dir, "setupcomplete.log")
	if err := os.WriteFile(setupLog, []byte("fenpod-setupcomplete ok\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FENPOD_AGENT_SETUPCOMPLETE_LOG", setupLog)

	cfg := agent.DefaultConfig()
	cfg.Workdir = workdir
	cfg.TokenFile = tokenPath
	cfg.Profile = "setup"
	cfg.Listen = "127.0.0.1:0"
	srv, err := agent.NewServer(cfg, "test-token-secret")
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/v1/ready", nil)
	req.Header.Set("Authorization", authHeader("test-token-secret"))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on setup profile, got %d", resp.StatusCode)
	}
}
