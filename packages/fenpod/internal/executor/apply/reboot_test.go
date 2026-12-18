package apply

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod/internal/agent"
)

func TestRestoreRebootActionWithRetry(t *testing.T) {
	var calls atomic.Int32
	prev := postSetupRestoreRebootAction
	t.Cleanup(func() { postSetupRestoreRebootAction = prev })
	postSetupRestoreRebootAction = func(string) error {
		n := calls.Add(1)
		if n < 3 {
			return fmt.Errorf("qmp busy")
		}
		return nil
	}
	if err := restoreRebootActionWithRetry(t.TempDir(), 3); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 3 {
		t.Fatalf("calls=%d", calls.Load())
	}
}

func TestWaitGuestAfterCatalogRebootUnfreezesPaused(t *testing.T) {
	t.Setenv("FENPOD_GUEST_REBOOT_WAIT_INTERVAL_SEC", "1")
	t.Setenv("FENPOD_GUEST_REBOOT_READY_STABLE_POLLS", "1")
	t.Setenv("FENPOD_GUEST_REBOOT_MIN_UPTIME_SEC", "0")
	t.Setenv("FENPOD_ARTIFACT_HTTP", "0")

	var readyOK atomic.Bool
	var restores, resets atomic.Int32
	prevRestore := postSetupRestoreRebootAction
	prevQuery := postSetupQueryRunState
	prevReset := postSetupResetVM
	t.Cleanup(func() {
		postSetupRestoreRebootAction = prevRestore
		postSetupQueryRunState = prevQuery
		postSetupResetVM = prevReset
	})
	postSetupRestoreRebootAction = func(string) error {
		restores.Add(1)
		return nil
	}
	postSetupQueryRunState = func(string) (string, error) { return "shutdown", nil }
	postSetupResetVM = func(string) error {
		resets.Add(1)
		readyOK.Store(true)
		return nil
	}

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/v1/ready":
			if !readyOK.Load() {
				w.WriteHeader(http.StatusServiceUnavailable)
				_ = json.NewEncoder(w).Encode(map[string]any{"ready": false})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"ready": true})
		case r.URL.Path == "/v1/info":
			if !readyOK.Load() {
				_ = json.NewEncoder(w).Encode(map[string]any{"ready": false, "uptimeSeconds": 1})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"ready": true, "uptimeSeconds": 120})
		case r.URL.Path == "/v1/health":
			w.WriteHeader(http.StatusOK)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(ts.Close)

	c := agent.Client{BaseURL: ts.URL, Token: "tok", Timeout: time.Second}
	if err := waitGuestAfterCatalogReboot(&c, nil, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if restores.Load() != 1 || resets.Load() != 1 {
		t.Fatalf("restores=%d resets=%d", restores.Load(), resets.Load())
	}
}
