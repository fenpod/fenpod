package guest

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod/internal/agent"
)

func TestStagePlanArtifactsCopiesAndSetsPath(t *testing.T) {
	payload := []byte("MZ-fake-installer-bytes")
	sum := sha256.Sum256(payload)
	digest := hex.EncodeToString(sum[:])

	var gotPath string
	var gotBody []byte
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPut && strings.Contains(r.URL.Path, "/v1/files/") {
			gotPath = r.URL.Path
			gotBody, _ = io.ReadAll(r.Body)
			w.WriteHeader(http.StatusOK)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(ts.Close)

	root := t.TempDir()
	hostDir := filepath.Join(root, ".cache", "fenpod", "catalog-staging", "fake-exe", "staged")
	if err := os.MkdirAll(hostDir, 0o755); err != nil {
		t.Fatal(err)
	}
	hostFile := filepath.Join(hostDir, "fake.exe")
	if err := os.WriteFile(hostFile, payload, 0o644); err != nil {
		t.Fatal(err)
	}

	plan := map[string]any{
		"version": 1,
		"steps": []any{
			map[string]any{
				"package_id": "fake-exe",
				"provider":   "exe",
				"install": map[string]any{
					"filename": "fake.exe",
					"url":      "http://example.invalid/fake.exe",
					"sha256":   digest,
				},
			},
		},
	}

	c := agent.Client{BaseURL: ts.URL, Token: "tok", Timeout: time.Second}
	if err := StagePlanArtifacts(&c, plan, root); err != nil {
		t.Fatalf("stage: %v", err)
	}
	steps := plan["steps"].([]map[string]any)
	if got := steps[0]["artifact_path"]; got != GuestCatalogStagingDir+`\fake.exe` {
		t.Fatalf("artifact_path=%v", got)
	}
	if !strings.Contains(gotPath, "fake.exe") {
		t.Fatalf("guest put path=%s", gotPath)
	}
	if string(gotBody) != string(payload) {
		t.Fatalf("body mismatch len=%d", len(gotBody))
	}
}
