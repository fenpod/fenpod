package tasks_test

import (
	"archive/zip"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/jobs"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/tasks"
)

func TestArtifactFetchRelativeURL(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/artifacts/payload.bin" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte("artifact-bytes"))
	}))
	defer srv.Close()

	dir := t.TempDir()
	ex := tasks.NewExecutor(tasks.ExecutorConfig{
		Jobs:             jobs.NewManager(""),
		Allowed:          tasks.DefaultAllowedTasks,
		Workdir:          dir,
		ArtifactHTTPBase: srv.URL,
	})
	payload, _ := json.Marshal(map[string]string{
		"url":       "artifacts/payload.bin",
		"dest_path": filepath.Join(dir, "out.bin"),
	})
	res, err := ex.Run(context.Background(), "artifact.fetch", payload)
	if err != nil {
		t.Fatal(err)
	}
	if !res.OK {
		t.Fatalf("result: %#v", res)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "out.bin"))
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != "artifact-bytes" {
		t.Fatalf("got %q", raw)
	}
}

func TestArchiveExtractZip(t *testing.T) {
	dir := t.TempDir()
	zipPath := filepath.Join(dir, "bundle.zip")
	dest := filepath.Join(dir, "extracted")
	createTestZip(t, zipPath, map[string]string{"hello.txt": "zip-content"})

	ex := tasks.NewExecutor(tasks.ExecutorConfig{
		Jobs:    jobs.NewManager(""),
		Allowed: tasks.DefaultAllowedTasks,
		Workdir: dir,
	})
	payload, _ := json.Marshal(map[string]string{
		"archive_path": zipPath,
		"dest_dir":     dest,
	})
	res, err := ex.Run(context.Background(), "archive.extract", payload)
	if err != nil {
		t.Fatal(err)
	}
	if !res.OK {
		t.Fatalf("result: %#v", res)
	}
	got, err := os.ReadFile(filepath.Join(dest, "hello.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "zip-content" {
		t.Fatalf("got %q", got)
	}
}

func TestArchiveExtractRejectsUnsupportedType(t *testing.T) {
	dir := t.TempDir()
	bad := filepath.Join(dir, "data.tar")
	if err := os.WriteFile(bad, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	ex := tasks.NewExecutor(tasks.ExecutorConfig{Jobs: jobs.NewManager(""), Allowed: tasks.DefaultAllowedTasks})
	payload, _ := json.Marshal(map[string]string{"archive_path": bad, "dest_dir": filepath.Join(dir, "out")})
	res, err := ex.Run(context.Background(), "archive.extract", payload)
	if err != nil {
		t.Fatal(err)
	}
	if res.OK || res.ExitCode != 400 {
		t.Fatalf("expected 400, got %#v", res)
	}
}

func TestSetupAllowListIsSubsetOfRuntime(t *testing.T) {
	runtimeSet := map[string]bool{}
	for _, tname := range tasks.DefaultAllowedTasks {
		runtimeSet[tname] = true
	}
	for _, tname := range tasks.SetupAllowedTasks {
		if !runtimeSet[tname] {
			t.Fatalf("setup task %q missing from runtime allow list", tname)
		}
	}
}

func createTestZip(t *testing.T, zipPath string, files map[string]string) {
	t.Helper()
	f, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	w := zip.NewWriter(f)
	for name, content := range files {
		entry, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestCatalogPlanAsyncJob(t *testing.T) {
	dir := t.TempDir()
	jm := jobs.NewManager("")
	ex := tasks.NewExecutor(tasks.ExecutorConfig{
		Jobs:    jm,
		Allowed: tasks.DefaultAllowedTasks,
		Workdir: dir,
	})
	payload, _ := json.Marshal(map[string]any{
		"plan": map[string]any{
			"version": 1,
			"steps":   []any{},
		},
		"log_path": "plan.log",
	})
	res, err := ex.Run(context.Background(), "fenpod.catalog-plan", payload)
	if err != nil {
		t.Fatal(err)
	}
	if res.Mode != tasks.TaskModeAsync || res.JobID == "" {
		t.Fatalf("expected async job, got %#v", res)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		job, ok := jm.Get(res.JobID)
		if ok && (job.Status == jobs.StatusComplete || job.Status == jobs.StatusFailed) {
			if job.Status != jobs.StatusComplete {
				t.Fatalf("job failed: %+v", job)
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("async catalog plan job did not finish")
}

func TestArtifactFetchRejectsOutsideWorkdir(t *testing.T) {
	dir := t.TempDir()
	ex := tasks.NewExecutor(tasks.ExecutorConfig{
		Jobs:             jobs.NewManager(""),
		Allowed:          tasks.DefaultAllowedTasks,
		Workdir:          dir,
		ArtifactHTTPBase: "http://127.0.0.1:1",
	})
	payload, _ := json.Marshal(map[string]string{
		"url":       "http://127.0.0.1:1/x.bin",
		"dest_path": filepath.Join("..", "escape.bin"),
	})
	res, err := ex.Run(context.Background(), "artifact.fetch", payload)
	if err != nil {
		t.Fatal(err)
	}
	if res.OK {
		t.Fatalf("expected failure, got %#v", res)
	}
}

func TestArtifactFetchRejectsDisallowedHost(t *testing.T) {
	dir := t.TempDir()
	ex := tasks.NewExecutor(tasks.ExecutorConfig{
		Jobs:             jobs.NewManager(""),
		Allowed:          tasks.DefaultAllowedTasks,
		Workdir:          dir,
		ArtifactHTTPBase: "http://10.0.2.2:18765/harness",
	})
	payload, _ := json.Marshal(map[string]string{
		"url":       "https://evil.example/x.bin",
		"dest_path": "out.bin",
	})
	res, err := ex.Run(context.Background(), "artifact.fetch", payload)
	if err != nil {
		t.Fatal(err)
	}
	if res.OK {
		t.Fatalf("expected failure, got %#v", res)
	}
}
