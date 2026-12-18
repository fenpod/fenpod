package apply

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod/internal/agent"
	"github.com/fenpod/fenpod/packages/fenpod/internal/project"
)

func TestApplyGuestCatalogPlanDryRun(t *testing.T) {
	ws := t.TempDir()
	planPath := filepath.Join(ws, ".fenpod", "guest-catalog-plan.json")
	if err := os.MkdirAll(filepath.Dir(planPath), 0o755); err != nil {
		t.Fatal(err)
	}
	plan := map[string]any{
		"version": 1,
		"steps": []any{
			map[string]any{
				"package_id": "git",
				"provider":   "winget",
				"install":    map[string]any{"winget_id": "Git.Git"},
			},
		},
	}
	raw, _ := json.MarshalIndent(plan, "", "  ")
	if err := os.WriteFile(planPath, append(raw, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
	proj := &project.Project{WorkspaceRoot: ws, HarnessRoot: t.TempDir()}
	res := ApplyGuestCatalogPlan(ApplyOptions{
		Project:  proj,
		PlanPath: planPath,
		DryRun:   true,
	})
	if !res.OK || res.Status != "dry_run" {
		t.Fatalf("%+v", res)
	}
	if !strings.Contains(res.Message, "1 catalog step") {
		t.Fatalf("%s", res.Message)
	}
}

func TestApplyGuestCatalogPlanEmptyOK(t *testing.T) {
	res := ApplyGuestCatalogPlan(ApplyOptions{
		Plan: map[string]any{"version": 1, "steps": []any{}},
	})
	if !res.OK || res.Status != "guest_ok" {
		t.Fatalf("%+v", res)
	}
}

func TestApplyGuestCatalogPlanViaAgent(t *testing.T) {
	var gotPayload map[string]any
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization") == "Bearer tok"
		switch {
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/v1/health"):
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"status":"ok"}`))
		case r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/v1/files/"):
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":"not found"}`))
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/v1/tasks/fenpod.catalog-plan") && auth:
			var wrap map[string]any
			_ = json.NewDecoder(r.Body).Decode(&wrap)
			gotPayload, _ = wrap["payload"].(map[string]any)
			w.WriteHeader(http.StatusAccepted)
			_ = json.NewEncoder(w).Encode(map[string]any{"mode": "async", "ok": true, "jobId": "j-apply"})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/jobs/j-apply" && auth:
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "complete", "exitCode": 0})
		case strings.HasSuffix(r.URL.Path, "/stdout") || strings.HasSuffix(r.URL.Path, "/stderr"):
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"ok":true}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(ts.Close)
	c := agent.Client{BaseURL: ts.URL, Token: "tok", Timeout: time.Second}
	t.Setenv("FENPOD_APPLY_HEALTH_GATE_WARN_ONLY", "1")
	t.Setenv("FENPOD_SETUPCOMPLETE_WARN_ONLY", "1")
	ws := t.TempDir()
	proj := &project.Project{WorkspaceRoot: ws, HarnessRoot: t.TempDir()}
	res := ApplyGuestCatalogPlan(ApplyOptions{
		Project:  proj,
		Client:   &c,
		SkipGate: false,
		Plan: map[string]any{
			"version": 1,
			"steps": []any{
				map[string]any{"package_id": "git", "provider": "winget", "install": map[string]any{"winget_id": "Git.Git"}},
			},
		},
		Timeout: time.Second,
	})
	if !res.OK {
		t.Fatalf("%+v", res)
	}
	if res.JobID != "j-apply" {
		t.Fatalf("%+v", res)
	}
	if gotPayload == nil {
		t.Fatal("missing payload")
	}
}

func TestApplyGuestCatalogPlanRebootWaitsAndRetries(t *testing.T) {
	t.Setenv("FENPOD_CATALOG_REBOOT_PASSES", "2")
	t.Setenv("FENPOD_GUEST_REBOOT_WAIT_MAX_ATTEMPTS", "5")
	t.Setenv("FENPOD_GUEST_REBOOT_WAIT_INTERVAL_SEC", "1")
	t.Setenv("FENPOD_GUEST_REBOOT_READY_STABLE_POLLS", "1")
	t.Setenv("FENPOD_GUEST_REBOOT_MIN_UPTIME_SEC", "0")
	t.Setenv("FENPOD_ARTIFACT_HTTP", "0")

	var posts atomic.Int32
	jobN := 0
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization") == "Bearer tok"
		switch {
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/v1/ready") && auth:
			_ = json.NewEncoder(w).Encode(map[string]any{"ready": true})
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/v1/info") && auth:
			_ = json.NewEncoder(w).Encode(map[string]any{"ready": true, "uptimeSeconds": 999})
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/v1/health"):
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"status":"ok"}`))
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/v1/tasks/fenpod.catalog-plan") && auth:
			n := int(posts.Add(1))
			jobN = n
			w.WriteHeader(http.StatusAccepted)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"mode": "async", "ok": true, "jobId": "j-" + strconv.Itoa(n),
			})
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/v1/jobs/j-") && auth &&
			!strings.HasSuffix(r.URL.Path, "/stdout") && !strings.HasSuffix(r.URL.Path, "/stderr"):
			id := strings.TrimPrefix(r.URL.Path, "/v1/jobs/")
			exit := 0
			if id == "j-1" {
				exit = CatalogPlanExitReboot
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "complete", "exitCode": exit})
		case strings.HasSuffix(r.URL.Path, "/stdout") || strings.HasSuffix(r.URL.Path, "/stderr"):
			w.WriteHeader(http.StatusOK)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(ts.Close)

	c := agent.Client{BaseURL: ts.URL, Token: "tok", Timeout: 5 * time.Second}
	res := ApplyGuestCatalogPlan(ApplyOptions{
		Client:   &c,
		SkipGate: true,
		Plan: map[string]any{
			"version": 1,
			"steps": []any{
				map[string]any{"package_id": "git", "provider": "winget", "install": map[string]any{"winget_id": "Git.Git"}},
			},
		},
		Timeout: 5 * time.Second,
	})
	if !res.OK {
		t.Fatalf("%+v", res)
	}
	if posts.Load() != 2 {
		t.Fatalf("expected 2 catalog-plan posts after reboot, got %d (last job %d)", posts.Load(), jobN)
	}
}

func TestApplyGuestCatalogPlanMaxRebootPassesMessage(t *testing.T) {
	t.Setenv("FENPOD_CATALOG_REBOOT_PASSES", "1")
	t.Setenv("FENPOD_ARTIFACT_HTTP", "0")

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && strings.Contains(r.URL.Path, "/v1/tasks/fenpod.catalog-plan"):
			w.WriteHeader(http.StatusAccepted)
			_ = json.NewEncoder(w).Encode(map[string]any{"mode": "async", "ok": true, "jobId": "j-r"})
		case r.URL.Path == "/v1/jobs/j-r":
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "complete", "exitCode": CatalogPlanExitReboot})
		case strings.HasSuffix(r.URL.Path, "/stdout") || strings.HasSuffix(r.URL.Path, "/stderr"):
			w.WriteHeader(http.StatusOK)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(ts.Close)

	c := agent.Client{BaseURL: ts.URL, Token: "tok", Timeout: time.Second}
	res := ApplyGuestCatalogPlan(ApplyOptions{
		Client:   &c,
		SkipGate: true,
		Plan: map[string]any{
			"version": 1,
			"steps": []any{
				map[string]any{"package_id": "git", "provider": "winget", "install": map[string]any{"winget_id": "Git.Git"}},
			},
		},
		Timeout: time.Second,
	})
	if res.OK {
		t.Fatalf("expected failure, got %+v", res)
	}
	if !strings.Contains(res.Message, "max reboot passes") && !strings.Contains(res.Message, "301") {
		t.Fatalf("message=%q", res.Message)
	}
}
