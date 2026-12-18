package apply

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/fenpod/fenpod/packages/fenpod-core/transfer"
	"github.com/fenpod/fenpod/packages/fenpod/internal/agent"
)

func TestStageGuestScriptCopiesPutsAll(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a.txt")
	b := filepath.Join(dir, "b.txt")
	if err := os.WriteFile(a, []byte("A"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(b, []byte("BB"), 0o644); err != nil {
		t.Fatal(err)
	}

	var puts atomic.Int32
	paths := map[string]string{}
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodPut && strings.Contains(r.URL.Path, "/v1/files/"):
			puts.Add(1)
			body, _ := io.ReadAll(r.Body)
			paths[r.URL.Path] = string(body)
			digest := transfer.HexSHA256(body)
			w.Header().Set(transfer.HeaderSHA256, digest)
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusNotFound)
			_ = json.NewEncoder(w).Encode(map[string]any{"error": "nope"})
		}
	}))
	t.Cleanup(ts.Close)

	c := agent.Client{BaseURL: ts.URL, Token: "tok"}
	install := map[string]any{
		"copy": []any{
			map[string]any{"from": a, "to": "payload/a.txt"},
			map[string]any{"from": b, "to": "payload/b.txt"},
		},
	}
	if err := stageGuestScriptCopies(&c, nil, dir, install); err != nil {
		t.Fatal(err)
	}
	if puts.Load() != 2 {
		t.Fatalf("puts=%d paths=%v", puts.Load(), paths)
	}
	foundA, foundB := false, false
	for p, body := range paths {
		if strings.Contains(p, "a.txt") && body == "A" {
			foundA = true
		}
		if strings.Contains(p, "b.txt") && body == "BB" {
			foundB = true
		}
	}
	if !foundA || !foundB {
		t.Fatalf("paths=%v", paths)
	}
}

func TestStageGuestScriptCopiesMissingHostFile(t *testing.T) {
	install := map[string]any{
		"copy": []any{
			map[string]any{"from": filepath.Join(t.TempDir(), "missing.bin"), "to": "x.bin"},
		},
	}
	c := agent.Client{BaseURL: "http://127.0.0.1:1", Token: "tok"}
	err := stageGuestScriptCopies(&c, nil, t.TempDir(), install)
	if err == nil || !strings.HasPrefix(err.Error(), "copy failed: ") {
		t.Fatalf("err=%v", err)
	}
}
