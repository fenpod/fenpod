package jobs_test

import (
	"context"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/jobs"
)

func TestCreateRequiresCommand(t *testing.T) {
	_, err := jobs.NewManager("").Create(jobs.CreateRequest{}, nil)
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestCreateFuncSuccess(t *testing.T) {
	m := jobs.NewManager("")
	job, err := m.CreateFunc("test.task", func(ctx context.Context) (int, string, string, string) {
		return 0, `{"ok":true}`, "", ""
	})
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		got, ok := m.Get(job.ID)
		if ok && got.Status == jobs.StatusComplete {
			if got.ExitCode == nil || *got.ExitCode != 0 {
				t.Fatalf("exit=%v", got.ExitCode)
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("job did not complete: %+v", job)
}

func TestCreateFuncFailure(t *testing.T) {
	m := jobs.NewManager("")
	job, err := m.CreateFunc("test.task", func(ctx context.Context) (int, string, string, string) {
		return 7, "", "stderr", "task failed"
	})
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		got, ok := m.Get(job.ID)
		if ok && got.Status == jobs.StatusFailed {
			if got.Error == "" || !strings.Contains(got.Error, "task failed") {
				t.Fatalf("unexpected error: %+v", got)
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("job did not fail: %+v", job)
}

func TestCreateFuncCatalogRebootExitIsComplete(t *testing.T) {
	m := jobs.NewManager("")
	job, err := m.CreateFunc("fenpod.catalog-plan", func(ctx context.Context) (int, string, string, string) {
		return jobs.ExitCatalogReboot, `{"reboot":true}`, "", ""
	})
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		got, ok := m.Get(job.ID)
		if ok && got.Status == jobs.StatusComplete {
			if got.ExitCode == nil || *got.ExitCode != jobs.ExitCatalogReboot {
				t.Fatalf("exit=%v status=%s", got.ExitCode, got.Status)
			}
			return
		}
		if ok && got.Status == jobs.StatusFailed {
			t.Fatalf("exit 301 must not be failed: %+v", got)
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("job did not complete: %+v", job)
}

func TestGetNotFound(t *testing.T) {
	_, ok := jobs.NewManager("").Get("missing")
	if ok {
		t.Fatal("expected missing job")
	}
}

func TestCreateEchoJob(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses sh echo for portable subprocess test")
	}
	m := jobs.NewManager("")
	job, err := m.Create(jobs.CreateRequest{Command: []string{"sh", "-c", "echo hello-agent"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		got, ok := m.Get(job.ID)
		if ok && got.Status == jobs.StatusComplete {
			out, _ := m.Stdout(job.ID)
			if !strings.Contains(out, "hello-agent") {
				t.Fatalf("stdout=%q", out)
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("echo job did not complete")
}
