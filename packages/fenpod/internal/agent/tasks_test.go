package agent

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestRunCatalogPlanTaskPayload(t *testing.T) {
	var gotBody map[string]any
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization") == "Bearer tok"
		switch {
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/v1/tasks/fenpod.catalog-plan") && auth:
			var wrap map[string]any
			_ = json.NewDecoder(r.Body).Decode(&wrap)
			gotBody, _ = wrap["payload"].(map[string]any)
			w.WriteHeader(http.StatusAccepted)
			_ = json.NewEncoder(w).Encode(map[string]any{"mode": "async", "ok": true, "jobId": "jp1"})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/jobs/jp1" && auth:
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "complete", "exitCode": 0})
		case strings.HasSuffix(r.URL.Path, "/stdout") || strings.HasSuffix(r.URL.Path, "/stderr"):
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"ok":true}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(ts.Close)
	c := Client{BaseURL: ts.URL, Token: "tok"}
	plan := map[string]any{"version": 1, "steps": []any{}}
	res := c.RunCatalogPlanTask(plan, CatalogPlanTaskOptions{
		LogPath: `C:\ProgramData\fenpod\logs\install-catalog-plan.log`,
		Timeout: time.Second,
		Progress: map[string]any{
			"run_id":     "run-1",
			"package_id": "catalog-plan",
			"phase":      "guest-catalog-plan",
		},
	})
	if !res.OK || res.JobID != "jp1" {
		t.Fatalf("%+v", res)
	}
	if gotBody["log_path"] != `C:\ProgramData\fenpod\logs\install-catalog-plan.log` {
		t.Fatalf("%v", gotBody)
	}
	if gotBody["run_id"] != "run-1" {
		t.Fatalf("run_id %v", gotBody)
	}
	inner, _ := gotBody["plan"].(map[string]any)
	if inner["version"].(float64) != 1 {
		t.Fatalf("%v", inner)
	}
}

func TestRunCatalogPackageTaskPayload(t *testing.T) {
	var gotBody map[string]any
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization") == "Bearer tok"
		switch {
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/v1/tasks/fenpod.catalog-package") && auth:
			var wrap map[string]any
			_ = json.NewDecoder(r.Body).Decode(&wrap)
			gotBody, _ = wrap["payload"].(map[string]any)
			_ = json.NewEncoder(w).Encode(map[string]any{"mode": "sync", "ok": true, "data": map[string]any{"ok": true}})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(ts.Close)
	c := Client{BaseURL: ts.URL, Token: "tok"}
	res := c.RunCatalogPackageTask(CatalogPackageTaskOptions{
		PackageID: "git",
		Provider:  "winget",
		Install:   map[string]any{"winget_id": "Git.Git"},
		Timeout:   time.Second,
	})
	if !res.OK {
		t.Fatalf("%+v", res)
	}
	if gotBody["package_id"] != "git" || gotBody["provider"] != "winget" {
		t.Fatalf("%v", gotBody)
	}
}

func TestRunServiceTaskPayload(t *testing.T) {
	var gotPath string
	var gotBody map[string]any
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		var wrap map[string]any
		_ = json.NewDecoder(r.Body).Decode(&wrap)
		gotBody, _ = wrap["payload"].(map[string]any)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"mode": "sync", "ok": true,
			"data": map[string]any{"services": []any{map[string]any{"name": "FenpodAgent"}}},
		})
	}))
	t.Cleanup(ts.Close)
	c := Client{BaseURL: ts.URL, Token: "tok"}
	res := c.RunServiceTask(ServiceTaskOptions{Action: "list", Timeout: time.Second})
	if !res.OK {
		t.Fatalf("%+v", res)
	}
	if !strings.HasSuffix(gotPath, "/v1/tasks/windows.service-list") {
		t.Fatalf("path=%s", gotPath)
	}
	res = c.RunServiceTask(ServiceTaskOptions{Action: "start", Name: "Spooler", Resilient: true, Timeout: time.Second})
	if !res.OK {
		t.Fatalf("%+v", res)
	}
	if gotBody["name"] != "Spooler" || gotBody["resilient"] != true {
		t.Fatalf("%v", gotBody)
	}
	bad := c.RunServiceTask(ServiceTaskOptions{Action: "explode"})
	if bad.OK || bad.ExitCode != 2 {
		t.Fatalf("%+v", bad)
	}
}
