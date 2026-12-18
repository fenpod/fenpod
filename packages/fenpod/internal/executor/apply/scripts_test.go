package apply

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/fenpod/fenpod/packages/fenpod/internal/agent"
	"github.com/fenpod/fenpod/packages/fenpod/internal/catalog"
	"github.com/fenpod/fenpod/packages/fenpod/internal/project"
)

func TestGuestScriptInstallsDryRunPlansURLCatalog(t *testing.T) {
	pkgs := []catalog.ResolvedPackage{{
		Spec: catalog.InstallSpec{Raw: "url-demo:latest"}, PackageID: "url-demo",
		Provider: "guest_url_catalog",
		Install: map[string]any{
			"items": []any{
				map[string]any{"id": "a", "url": "https://example.com/a.exe", "filename": "a.exe"},
			},
		},
	}}
	res := GuestScriptInstalls(GuestScriptInstallOptions{Packages: pkgs, DryRun: true})
	if !res.OK || res.Status != "dry_run" {
		t.Fatalf("%+v", res)
	}
	if len(res.GuestSteps) != 1 || res.GuestSteps[0]["provider"] != "guest_url_catalog" {
		t.Fatalf("%v", res.GuestSteps)
	}
}

func TestGuestScriptInstallsDryRunPlansGuestScript(t *testing.T) {
	pkgs := []catalog.ResolvedPackage{{
		Spec: catalog.InstallSpec{Raw: "hook:latest"}, PackageID: "hook",
		Provider: "guest_script",
		Install:  map[string]any{"script": "scripts/Hook.ps1"},
	}}
	res := GuestScriptInstalls(GuestScriptInstallOptions{Packages: pkgs, DryRun: true})
	if !res.OK || res.Status != "dry_run" || !strings.Contains(res.Message, "1 guest_script") {
		t.Fatalf("%+v", res)
	}
}

func TestGuestURLCatalogViaAgent(t *testing.T) {
	var wrotePath string
	var taskType string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization") == "Bearer tok"
		switch {
		case r.Method == http.MethodPut && strings.Contains(r.URL.Path, "/v1/files/") && auth:
			wrotePath = r.URL.Path
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodPost && strings.Contains(r.URL.Path, "/v1/tasks/") && auth:
			taskType = filepath.Base(r.URL.Path)
			w.WriteHeader(http.StatusAccepted)
			_ = json.NewEncoder(w).Encode(map[string]any{"mode": "async", "ok": true, "jobId": "j-url"})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/jobs/j-url" && auth:
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "complete", "exitCode": 0})
		case strings.HasSuffix(r.URL.Path, "/stdout") || strings.HasSuffix(r.URL.Path, "/stderr"):
			w.WriteHeader(http.StatusOK)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(ts.Close)

	harness := t.TempDir()
	scriptDir := filepath.Join(harness, "packages", "windows-vm", "scripts")
	if err := os.MkdirAll(scriptDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(scriptDir, "Install-GuestUrlCatalog.ps1"), []byte("# stub\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	proj := &project.Project{WorkspaceRoot: t.TempDir(), HarnessRoot: harness}
	c := agent.Client{BaseURL: ts.URL, Token: "tok"}
	pkgs := []catalog.ResolvedPackage{{
		PackageID: "url-demo", Provider: "guest_url_catalog",
		Install: map[string]any{
			"items": []any{
				map[string]any{"id": "a", "url": "https://example.com/a.exe", "filename": "a.exe"},
			},
		},
	}}
	res := GuestScriptInstalls(GuestScriptInstallOptions{
		Project: proj, Packages: pkgs, Client: &c,
	})
	if !res.OK {
		t.Fatalf("%+v", res)
	}
	if taskType != "fenpod.guest-url-catalog" {
		t.Fatalf("task=%q wrote=%q", taskType, wrotePath)
	}
	if wrotePath == "" {
		t.Fatal("expected manifest upload")
	}
}

func TestGuestScriptInstallsAgentTaskDryRun(t *testing.T) {
	res := GuestScriptInstalls(GuestScriptInstallOptions{
		DryRun: true,
		Packages: []catalog.ResolvedPackage{{
			PackageID: "dotnet", Provider: "agent_task",
			Install: map[string]any{"task": "fenpod.toolchain-install", "payload": map[string]any{"recipe": "dotnet"}},
		}},
	})
	if !res.OK || res.Status != "dry_run" {
		t.Fatalf("%+v", res)
	}
	msg, _ := res.GuestSteps[0]["message"].(string)
	if !strings.Contains(msg, "fenpod.toolchain-install") {
		t.Fatalf("%v", res.GuestSteps)
	}
}

func TestGuestScriptInstallsAgentTaskViaAgent(t *testing.T) {
	t.Setenv("FENPOD_AGENT_USE_TASKS", "1")
	var gotTask string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization") == "Bearer tok"
		switch {
		case r.Method == http.MethodPost && strings.Contains(r.URL.Path, "/v1/tasks/") && auth:
			gotTask = filepath.Base(r.URL.Path)
			w.WriteHeader(http.StatusAccepted)
			_ = json.NewEncoder(w).Encode(map[string]any{"mode": "async", "ok": true, "jobId": "j-task"})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/jobs/j-task" && auth:
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "complete", "exitCode": 0})
		case strings.HasSuffix(r.URL.Path, "/stdout") || strings.HasSuffix(r.URL.Path, "/stderr"):
			w.WriteHeader(http.StatusOK)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(ts.Close)
	c := agent.Client{BaseURL: ts.URL, Token: "tok"}
	res := GuestScriptInstalls(GuestScriptInstallOptions{
		Client: &c,
		Packages: []catalog.ResolvedPackage{{
			PackageID: "feat", Provider: "agent_task",
			Install: map[string]any{"task": "fenpod.optional-features-apply", "payload": map[string]any{"features": []any{"IIS"}}},
		}},
	})
	if !res.OK {
		t.Fatalf("%+v", res)
	}
	if gotTask != "fenpod.optional-features-apply" {
		t.Fatalf("task=%q", gotTask)
	}
}

func TestGuestScriptInstallsAgentTaskRequiresTasksFlag(t *testing.T) {
	t.Setenv("FENPOD_AGENT_USE_TASKS", "0")
	c := agent.Client{BaseURL: "http://127.0.0.1:9", Token: "tok"}
	res := GuestScriptInstalls(GuestScriptInstallOptions{
		Client: &c,
		Packages: []catalog.ResolvedPackage{{
			PackageID: "x", Provider: "agent_task", Install: map[string]any{"task": "fenpod.probe-plan"},
		}},
	})
	if res.OK || res.Status != "guest_partial_failure" {
		t.Fatalf("%+v", res)
	}
	if !strings.Contains(res.Message, "x") {
		t.Fatalf("%s", res.Message)
	}
}

func TestGuestScriptInstallsAgentTaskExit301WaitsAndRetries(t *testing.T) {
	t.Setenv("FENPOD_AGENT_USE_TASKS", "1")
	t.Setenv("FENPOD_GUEST_SCRIPT_REBOOT_PASSES", "3")
	t.Setenv("FENPOD_GUEST_REBOOT_WAIT_MAX_ATTEMPTS", "5")
	t.Setenv("FENPOD_GUEST_REBOOT_WAIT_INTERVAL_SEC", "1")
	t.Setenv("FENPOD_GUEST_REBOOT_READY_STABLE_POLLS", "1")
	t.Setenv("FENPOD_GUEST_REBOOT_MIN_UPTIME_SEC", "0")
	t.Setenv("FENPOD_ARTIFACT_HTTP", "0")

	var posts atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization") == "Bearer tok"
		switch {
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/v1/ready") && auth:
			_ = json.NewEncoder(w).Encode(map[string]any{"ready": true})
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/v1/info") && auth:
			_ = json.NewEncoder(w).Encode(map[string]any{"ready": true, "uptimeSeconds": 999})
		case r.Method == http.MethodPost && strings.Contains(r.URL.Path, "/v1/tasks/fenpod.optional-features-apply") && auth:
			n := posts.Add(1)
			exit := CatalogPlanExitReboot
			if n >= 2 {
				exit = 0
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"mode": "sync", "ok": true, "exitCode": exit, "data": map[string]any{"ok": true},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(ts.Close)

	c := agent.Client{BaseURL: ts.URL, Token: "tok"}
	res := GuestScriptInstalls(GuestScriptInstallOptions{
		Client: &c,
		Packages: []catalog.ResolvedPackage{{
			PackageID: "demoapp-enable-iis", Provider: "agent_task",
			Install: map[string]any{
				"task":    "fenpod.optional-features-apply",
				"payload": map[string]any{"features": []any{"IIS-WebServerRole"}},
			},
		}},
	})
	if !res.OK {
		t.Fatalf("%+v", res)
	}
	if posts.Load() != 2 {
		t.Fatalf("posts=%d", posts.Load())
	}
}

func TestGuestScriptInstallsAgentTaskInterruptWaitsAndRetries(t *testing.T) {
	// DISM/optional-features often reboots before the job can return exit 301;
	// host sees agent unreachable (exit -1) and must wait + re-run (stamp/idempotent).
	t.Setenv("FENPOD_AGENT_USE_TASKS", "1")
	t.Setenv("FENPOD_GUEST_SCRIPT_REBOOT_PASSES", "3")
	t.Setenv("FENPOD_GUEST_REBOOT_WAIT_MAX_ATTEMPTS", "5")
	t.Setenv("FENPOD_GUEST_REBOOT_WAIT_INTERVAL_SEC", "1")
	t.Setenv("FENPOD_GUEST_REBOOT_READY_STABLE_POLLS", "1")
	t.Setenv("FENPOD_GUEST_REBOOT_MIN_UPTIME_SEC", "0")
	t.Setenv("FENPOD_ARTIFACT_HTTP", "0")

	var posts atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization") == "Bearer tok"
		switch {
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/v1/health"):
			w.WriteHeader(http.StatusOK)
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/v1/ready") && auth:
			_ = json.NewEncoder(w).Encode(map[string]any{"ready": true})
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/v1/info") && auth:
			_ = json.NewEncoder(w).Encode(map[string]any{"ready": true, "uptimeSeconds": 999})
		case r.Method == http.MethodPost && strings.Contains(r.URL.Path, "/v1/tasks/fenpod.optional-features-apply") && auth:
			n := posts.Add(1)
			if n == 1 {
				_ = json.NewEncoder(w).Encode(map[string]any{
					"mode": "sync", "ok": false, "exitCode": -1,
					"error": "agent unreachable while job was in-flight (agent may have restarted); last poll error: timeout",
				})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"mode": "sync", "ok": true, "exitCode": 0, "data": map[string]any{"ok": true, "skipped": true},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(ts.Close)

	c := agent.Client{BaseURL: ts.URL, Token: "tok"}
	res := GuestScriptInstalls(GuestScriptInstallOptions{
		Client: &c,
		Packages: []catalog.ResolvedPackage{{
			PackageID: "demoapp-enable-iis", Provider: "agent_task",
			Install: map[string]any{
				"task": "fenpod.optional-features-apply",
				"payload": map[string]any{
					"features":   []any{"IIS-WebServerRole"},
					"stamp_path": `C:\ProgramData\fenpod\demoapp-iis-enabled.stamp`,
				},
			},
		}},
	})
	if !res.OK {
		t.Fatalf("%+v", res)
	}
	if posts.Load() != 2 {
		t.Fatalf("posts=%d want 2 (interrupt then success)", posts.Load())
	}
}

func TestGuestScriptInstallsAgentTaskSoftFailureRetries(t *testing.T) {
	t.Setenv("FENPOD_AGENT_USE_TASKS", "1")
	t.Setenv("FENPOD_GUEST_PACKAGE_FAILURE_RETRIES", "2")
	t.Setenv("FENPOD_GUEST_PACKAGE_FAILURE_RETRY_BACKOFF_SEC", "0")
	t.Setenv("FENPOD_GUEST_SCRIPT_REBOOT_PASSES", "1")
	t.Setenv("FENPOD_ARTIFACT_HTTP", "0")

	var posts atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization") == "Bearer tok"
		switch {
		case r.Method == http.MethodPost && strings.Contains(r.URL.Path, "/v1/tasks/fenpod.repo-sync") && auth:
			n := posts.Add(1)
			if n == 1 {
				_ = json.NewEncoder(w).Encode(map[string]any{
					"mode": "sync", "ok": false, "exitCode": 1,
					"error": "extract: unexpected EOF",
				})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"mode": "sync", "ok": true, "exitCode": 0, "data": map[string]any{"status": "synced"},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(ts.Close)

	c := agent.Client{BaseURL: ts.URL, Token: "tok"}
	res := GuestScriptInstalls(GuestScriptInstallOptions{
		Client: &c,
		Packages: []catalog.ResolvedPackage{{
			PackageID: "demoapp-sync-repo", Provider: "agent_task",
			Install: map[string]any{
				"task": "fenpod.repo-sync",
				"payload": map[string]any{
					"url": "http://example/repo.zip",
				},
			},
		}},
	})
	if !res.OK {
		t.Fatalf("%+v", res)
	}
	if posts.Load() != 2 {
		t.Fatalf("posts=%d want 2 (EOF then success)", posts.Load())
	}
}

func TestGuestScriptInstallsAgentUpgradeDryRun(t *testing.T) {
	res := GuestScriptInstalls(GuestScriptInstallOptions{
		DryRun: true,
		Packages: []catalog.ResolvedPackage{{
			PackageID: "agent-up", Provider: "agent_upgrade",
			Install: map[string]any{"wait_timeout_seconds": 90},
		}},
	})
	if !res.OK || !strings.Contains(fmt.Sprint(res.GuestSteps[0]["message"]), "90") {
		t.Fatalf("%+v", res)
	}
}
