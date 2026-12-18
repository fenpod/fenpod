package agentupgrade

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod/internal/agent"
)

func TestUpgradeHappyPath(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "agent.exe")
	payload := []byte("MZ-fake-agent-binary")
	if err := os.WriteFile(bin, payload, 0o644); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(payload)
	wantSHA := hex.EncodeToString(sum[:])

	var healthCalls atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization") == "Bearer tok"
		switch {
		case r.Method == http.MethodPut && strings.Contains(r.URL.Path, "fenpod-agent-upgrade"):
			if !auth {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			w.WriteHeader(http.StatusOK)
		case strings.HasSuffix(r.URL.Path, "/v1/tasks/fenpod.guest-script"):
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "mode": "sync"})
		case r.URL.Path == "/v1/health":
			n := healthCalls.Add(1)
			if n == 1 {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"ok":true}`))
		case r.URL.Path == "/v1/ready":
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "ready": true})
		case r.URL.Path == "/v1/info":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"ready":  true,
				"deploy": map[string]any{"binary_sha256": wantSHA},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(ts.Close)

	c := agent.Client{BaseURL: ts.URL, Token: "tok", Timeout: time.Second}
	res := Upgrade(Options{
		Client: &c, HostBinary: bin, WaitTimeout: 2 * time.Second, PollInterval: time.Millisecond,
		Sleep: func(time.Duration) {},
	})
	if !res.OK {
		t.Fatalf("%+v", res)
	}
	if res.HostSHA256 != wantSHA {
		t.Fatalf("sha %s", res.HostSHA256)
	}
}
