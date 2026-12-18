package apply

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/fenpod/fenpod/packages/fenpod-core/protocol"
	"github.com/fenpod/fenpod/packages/fenpod/internal/agent"
	"github.com/fenpod/fenpod/packages/fenpod/internal/catalog"
)

func writeProtocolOKInfo(w http.ResponseWriter) {
	_ = json.NewEncoder(w).Encode(map[string]any{
		"version":   "0.1.1",
		"ready":     true,
		"protocols": protocol.Current().Map(),
	})
}

func useRealProtocolGate(t *testing.T) {
	t.Helper()
	prev := verifyGuestProtocols
	verifyGuestProtocols = defaultVerifyGuestProtocols
	t.Cleanup(func() { verifyGuestProtocols = prev })
}

// Soft-failure messages matching production incidents (repo-sync truncated zip, SLIRP EOF, etc.).
func TestGuestPackageSoftFailureRecoveryMatrix(t *testing.T) {
	useRealProtocolGate(t)
	messages := []string{
		"extract: unexpected EOF",
		"transfer download short_body url=http://10.0.2.2:18765/workspace/.fenpod/demoapp-repo.zip bytes=1024/50000000 attempt=3/3",
		"connection reset by peer",
		"download zip: unexpected EOF",
		"transfer download checksum_mismatch sha256_got=abc want=def",
	}

	for _, msg := range messages {
		t.Run(sanitizeName(msg), func(t *testing.T) {
			t.Setenv("FENPOD_AGENT_USE_TASKS", "1")
			t.Setenv("FENPOD_GUEST_PACKAGE_FAILURE_RETRIES", "2")
			t.Setenv("FENPOD_GUEST_PACKAGE_FAILURE_RETRY_BACKOFF_SEC", "0")
			t.Setenv("FENPOD_GUEST_SCRIPT_REBOOT_PASSES", "1")
			t.Setenv("FENPOD_ARTIFACT_HTTP", "0")

			var posts atomic.Int32
			ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/v1/info") {
					writeProtocolOKInfo(w)
					return
				}
				if r.Method != http.MethodPost || !strings.Contains(r.URL.Path, "/v1/tasks/fenpod.repo-sync") {
					w.WriteHeader(http.StatusNotFound)
					return
				}
				n := posts.Add(1)
				if n == 1 {
					_ = json.NewEncoder(w).Encode(map[string]any{
						"mode": "sync", "ok": false, "exitCode": 1, "error": msg,
					})
					return
				}
				_ = json.NewEncoder(w).Encode(map[string]any{
					"mode": "sync", "ok": true, "exitCode": 0, "data": map[string]any{"status": "synced"},
				})
			}))
			t.Cleanup(ts.Close)

			c := agent.Client{BaseURL: ts.URL, Token: "tok"}
			res := GuestScriptInstalls(GuestScriptInstallOptions{
				Client: &c,
				Packages: []catalog.ResolvedPackage{{
					PackageID: "demoapp-sync-repo", Provider: "agent_task",
					Install: map[string]any{
						"task":    "fenpod.repo-sync",
						"payload": map[string]any{"url": "http://example/repo.zip"},
					},
				}},
			})
			if !res.OK {
				t.Fatalf("%+v", res)
			}
			if posts.Load() != 2 {
				t.Fatalf("posts=%d want 2", posts.Load())
			}
		})
	}
}

func TestGuestPackageSoftFailureExhaustsRetries(t *testing.T) {
	useRealProtocolGate(t)
	t.Setenv("FENPOD_AGENT_USE_TASKS", "1")
	t.Setenv("FENPOD_GUEST_PACKAGE_FAILURE_RETRIES", "2")
	t.Setenv("FENPOD_GUEST_PACKAGE_FAILURE_RETRY_BACKOFF_SEC", "0")
	t.Setenv("FENPOD_GUEST_SCRIPT_REBOOT_PASSES", "1")
	t.Setenv("FENPOD_ARTIFACT_HTTP", "0")

	var posts atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/v1/info") {
			writeProtocolOKInfo(w)
			return
		}
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		posts.Add(1)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"mode": "sync", "ok": false, "exitCode": 1, "error": "extract: unexpected EOF",
		})
	}))
	t.Cleanup(ts.Close)

	c := agent.Client{BaseURL: ts.URL, Token: "tok"}
	res := GuestScriptInstalls(GuestScriptInstallOptions{
		Client: &c,
		Packages: []catalog.ResolvedPackage{{
			PackageID: "demoapp-sync-repo", Provider: "agent_task",
			Install: map[string]any{
				"task":    "fenpod.repo-sync",
				"payload": map[string]any{"url": "http://example/repo.zip"},
			},
		}},
	})
	if res.OK {
		t.Fatal("expected failure after retries exhausted")
	}
	// 1 initial + 2 failure retries = 3
	if posts.Load() != 3 {
		t.Fatalf("posts=%d want 3", posts.Load())
	}
	if !strings.Contains(res.Message, "unexpected EOF") && !strings.Contains(res.Message, "demoapp-sync-repo") {
		t.Fatalf("message=%s", res.Message)
	}
}

func TestGuestPackageSoftFailureDisabled(t *testing.T) {
	useRealProtocolGate(t)
	t.Setenv("FENPOD_AGENT_USE_TASKS", "1")
	t.Setenv("FENPOD_GUEST_PACKAGE_FAILURE_RETRIES", "0")
	t.Setenv("FENPOD_GUEST_SCRIPT_REBOOT_PASSES", "1")
	t.Setenv("FENPOD_ARTIFACT_HTTP", "0")

	var posts atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/v1/info") {
			writeProtocolOKInfo(w)
			return
		}
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		posts.Add(1)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"mode": "sync", "ok": false, "exitCode": 1, "error": "extract: unexpected EOF",
		})
	}))
	t.Cleanup(ts.Close)

	c := agent.Client{BaseURL: ts.URL, Token: "tok"}
	res := GuestScriptInstalls(GuestScriptInstallOptions{
		Client: &c,
		Packages: []catalog.ResolvedPackage{{
			PackageID: "demoapp-sync-repo", Provider: "agent_task",
			Install: map[string]any{
				"task":    "fenpod.repo-sync",
				"payload": map[string]any{"url": "http://example/repo.zip"},
			},
		}},
	})
	if res.OK || posts.Load() != 1 {
		t.Fatalf("ok=%v posts=%d", res.OK, posts.Load())
	}
}

func sanitizeName(s string) string {
	s = strings.ToLower(s)
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
		if b.Len() > 48 {
			break
		}
	}
	return b.String()
}
