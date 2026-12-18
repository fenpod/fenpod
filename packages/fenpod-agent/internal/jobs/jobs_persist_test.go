package jobs_test

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/jobs"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/taskhistory"
)

func TestCreateFuncPersistsToHistory(t *testing.T) {
	wd := t.TempDir()
	m := jobs.NewManager(wd)
	job, err := m.CreateFunc("test.task", func(ctx context.Context) (int, string, string, string) {
		return 0, `{"ok":true}`, "stderr-note", ""
	})
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		entry, ok := taskhistory.Lookup(wd, job.ID)
		if ok && entry.Status == string(jobs.StatusComplete) {
			if entry.Stdout != `{"ok":true}` || entry.Stderr != "stderr-note" {
				t.Fatalf("entry=%+v", entry)
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("job %s not persisted", job.ID)
}

func TestNewManagerContinuesJobSeq(t *testing.T) {
	wd := t.TempDir()
	m1 := jobs.NewManager(wd)
	job1, err := m1.CreateFunc("test.task", func(ctx context.Context) (int, string, string, string) {
		return 0, "ok", "", ""
	})
	if err != nil {
		t.Fatal(err)
	}
	waitComplete(t, m1, job1.ID)

	m2 := jobs.NewManager(wd)
	job2, err := m2.CreateFunc("test.task", func(ctx context.Context) (int, string, string, string) {
		return 0, "ok2", "", ""
	})
	if err != nil {
		t.Fatal(err)
	}
	if job2.ID == job1.ID {
		t.Fatalf("expected new id, got %s again", job2.ID)
	}
	// Let the job finish writing its logs before TempDir cleanup removes the directory.
	waitComplete(t, m2, job2.ID)
}

func TestCreateExecJobPersistsWithoutTaskType(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses sh echo for portable subprocess test")
	}
	wd := t.TempDir()
	m := jobs.NewManager(wd)
	job, err := m.Create(jobs.CreateRequest{Command: []string{"sh", "-c", "echo persisted-exec"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	waitComplete(t, m, job.ID)
	entry, ok := taskhistory.Lookup(wd, job.ID)
	if !ok {
		t.Fatal("missing history")
	}
	if entry.Status != string(jobs.StatusComplete) || !strings.Contains(entry.Stdout, "persisted-exec") {
		t.Fatalf("entry=%+v", entry)
	}
	if len(entry.Command) == 0 {
		t.Fatal("expected command slice in history")
	}
}

func waitComplete(t *testing.T, m *jobs.Manager, id string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		got, ok := m.Get(id)
		if ok && got.Status == jobs.StatusComplete {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("job %s did not complete", id)
}

func TestPersistPathUnderWorkdir(t *testing.T) {
	wd := t.TempDir()
	m := jobs.NewManager(wd)
	job, err := m.CreateFunc("test.task", func(ctx context.Context) (int, string, string, string) {
		return 0, "", "", ""
	})
	if err != nil {
		t.Fatal(err)
	}
	waitComplete(t, m, job.ID)
	path := filepath.Join(wd, "logs", "task-history.jsonl")
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("history file missing: %v", err)
	}
	_, ok := taskhistory.Lookup(wd, job.ID)
	if !ok {
		t.Fatal("expected persisted job")
	}
}
