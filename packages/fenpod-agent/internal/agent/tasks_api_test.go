package agent_test

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestTaskArchiveExtractHTTP(t *testing.T) {
	ts, base, workdir := testServerWorkdir(t)
	defer ts.Close()
	token := "test-token-secret"

	zipPath := filepath.Join(workdir, "bundle.zip")
	createZip(t, zipPath, map[string]string{"probe.txt": "ok"})
	dest := filepath.Join(workdir, "out")

	body, _ := json.Marshal(map[string]any{
		"payload": map[string]string{
			"archive_path": zipPath,
			"dest_dir":     dest,
		},
	})
	req, _ := http.NewRequest(http.MethodPost, base+"/v1/tasks/archive.extract", bytes.NewReader(body))
	req.Header.Set("Authorization", authHeader(token))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d", resp.StatusCode)
	}
	var result struct {
		OK bool `json:"ok"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		t.Fatal(err)
	}
	if !result.OK {
		t.Fatal("expected ok task result")
	}
	raw, err := os.ReadFile(filepath.Join(dest, "probe.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != "ok" {
		t.Fatalf("got %q", raw)
	}
}

func TestTaskArtifactFetchHTTP(t *testing.T) {
	artifactSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("from-host"))
	}))
	defer artifactSrv.Close()

	ts, base, workdir := testServerWorkdir(t)
	defer ts.Close()
	token := "test-token-secret"

	dest := filepath.Join(workdir, "fetched.bin")
	body, _ := json.Marshal(map[string]any{
		"payload": map[string]string{
			"url":       artifactSrv.URL + "/pkg.bin",
			"dest_path": dest,
		},
	})
	req, _ := http.NewRequest(http.MethodPost, base+"/v1/tasks/artifact.fetch", bytes.NewReader(body))
	req.Header.Set("Authorization", authHeader(token))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d", resp.StatusCode)
	}
	raw, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != "from-host" {
		t.Fatalf("got %q", raw)
	}
}

func TestTaskRequiresAuth(t *testing.T) {
	ts, base, _ := testServerWorkdir(t)
	defer ts.Close()
	req, _ := http.NewRequest(http.MethodPost, base+"/v1/tasks/archive.extract", bytes.NewReader([]byte(`{}`)))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status %d want 401", resp.StatusCode)
	}
}

func createZip(t *testing.T, zipPath string, files map[string]string) {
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
