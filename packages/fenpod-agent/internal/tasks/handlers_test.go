package tasks_test

import (
	"context"
	"encoding/json"
	"runtime"
	"testing"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/jobs"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/tasks"
)

func TestRegistryListsDefaultTasks(t *testing.T) {
	r := tasks.NewRegistry()
	tasks.RegisterAllHandlers(r)
	names := r.ListRegistered()
	if len(names) != len(tasks.DefaultAllowedTasks) {
		t.Fatalf("registered %d handlers, want %d", len(names), len(tasks.DefaultAllowedTasks))
	}
}

func TestAllowedTasks(t *testing.T) {
	if !tasks.Allowed("artifact.fetch", tasks.DefaultAllowedTasks) {
		t.Fatal("artifact.fetch should be allowed")
	}
	if tasks.Allowed("unknown.task", tasks.DefaultAllowedTasks) {
		t.Fatal("unknown.task should not be allowed")
	}
}

func TestResolveAllowedProfiles(t *testing.T) {
	setup := tasks.ResolveAllowed("setup", nil)
	if len(setup) != len(tasks.SetupAllowedTasks) {
		t.Fatalf("setup allow list len=%d", len(setup))
	}
	runtimeList := tasks.ResolveAllowed("runtime", nil)
	if len(runtimeList) != len(tasks.DefaultAllowedTasks) {
		t.Fatalf("runtime allow list len=%d", len(runtimeList))
	}
}

func TestPayloadDecodeCatalogPackage(t *testing.T) {
	raw := []byte(`{"provider":"exe","package_id":"test","install":{},"artifact_path":"C:\\tmp\\setup.exe"}`)
	var payload struct {
		Provider  string `json:"provider"`
		PackageID string `json:"package_id"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Provider != "exe" || payload.PackageID != "test" {
		t.Fatalf("unexpected payload: %#v", payload)
	}
}

func TestExecutorUnknownTask(t *testing.T) {
	reg := tasks.NewRegistry()
	ex := tasks.NewExecutor(tasks.ExecutorConfig{
		Registry: reg,
		Jobs:     jobs.NewManager(""),
	})
	_, err := ex.Run(context.Background(), "no.such.task", nil)
	if err == nil {
		t.Fatal("expected error for unknown task")
	}
}

func TestGuestProvisionCheckRequiresWindows(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("windows-only stub test")
	}
	ex := tasks.NewExecutor(tasks.ExecutorConfig{
		Jobs:    jobs.NewManager(""),
		Allowed: tasks.DefaultAllowedTasks,
	})
	res, err := ex.Run(context.Background(), "fenpod.guest-provision-check", json.RawMessage(`{"features":["IIS-WebServer"]}`))
	if err != nil {
		t.Fatal(err)
	}
	if res.OK {
		t.Fatal("expected failure on non-windows")
	}
	if res.Error == "" {
		t.Fatal("expected error message")
	}
}

func TestEnableRDPRequiresWindows(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("windows-only stub test")
	}
	ex := tasks.NewExecutor(tasks.ExecutorConfig{
		Jobs:    jobs.NewManager(""),
		Allowed: tasks.DefaultAllowedTasks,
	})
	res, err := ex.Run(context.Background(), "fenpod.enable-rdp", json.RawMessage(`{"features":["IIS-WebServer"]}`))
	if err != nil {
		t.Fatal(err)
	}
	if res.OK {
		t.Fatal("expected failure on non-windows")
	}
}

func TestCatalogPlanPayloadDecode(t *testing.T) {
	raw := []byte(`{"plan":{"version":1,"steps":[{"package_id":"a","provider":"winget","install":{"winget_id":"App"}}]},"run_id":"r1","log_path":"C:\\logs\\plan.log"}`)
	var payload struct {
		Plan struct {
			Version int `json:"version"`
		} `json:"plan"`
		RunID string `json:"run_id"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Plan.Version != 1 || payload.RunID != "r1" {
		t.Fatalf("unexpected: %#v", payload)
	}
}

func TestTaskNotAllowed(t *testing.T) {
	ex := tasks.NewExecutor(tasks.ExecutorConfig{
		Jobs:    jobs.NewManager(""),
		Allowed: []string{"artifact.fetch"},
	})
	res, err := ex.Run(context.Background(), "fenpod.enable-rdp", json.RawMessage(`{"features":["IIS-WebServer"]}`))
	if err != nil {
		t.Fatal(err)
	}
	if res.OK || res.ExitCode != 403 {
		t.Fatalf("expected 403, got %#v", res)
	}
}

func TestProbePlanRequiresWindows(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("windows-only stub test")
	}
	ex := tasks.NewExecutor(tasks.ExecutorConfig{
		Jobs:    jobs.NewManager(""),
		Allowed: tasks.DefaultAllowedTasks,
	})
	res, err := ex.Run(context.Background(), "fenpod.probe-plan", json.RawMessage(`{"plan":{"components":{"iis":{"checks":[{"name":"x","type":"file_exists","path":"C:\\missing"}]}}}}`))
	if err != nil {
		t.Fatal(err)
	}
	if res.OK {
		t.Fatal("expected failure on non-windows")
	}
}

func TestOptionalFeaturesApplyRequiresWindows(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("windows-only stub test")
	}
	jm := jobs.NewManager("")
	ex := tasks.NewExecutor(tasks.ExecutorConfig{
		Jobs:    jm,
		Allowed: tasks.DefaultAllowedTasks,
	})
	res, err := ex.Run(context.Background(), "fenpod.optional-features-apply", json.RawMessage(`{"features":["IIS-WebServer"]}`))
	if err != nil {
		t.Fatal(err)
	}
	if res.Mode != tasks.TaskModeAsync || res.JobID == "" {
		t.Fatalf("expected async enqueue, got %#v", res)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		job, ok := jm.Get(res.JobID)
		if ok && (job.Status == jobs.StatusComplete || job.Status == jobs.StatusFailed) {
			if job.Status != jobs.StatusFailed {
				t.Fatalf("expected non-windows job failure, got %+v", job)
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("async optional-features job did not finish")
}
