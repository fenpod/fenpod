package apply

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod/internal/agent"
)

func TestRebootPendingReasonsFromQuiescence(t *testing.T) {
	t.Setenv("FENPOD_SERVICING_REBOOT_DRAIN", "1")
	var infoHits, rebootHits atomic.Int32
	readyAfterReboot := false
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/v1/info":
			infoHits.Add(1)
			busy := []any{"servicing packages pending", "windows update reboot required"}
			if readyAfterReboot {
				busy = []any{}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"ready":         true,
				"uptimeSeconds": 200,
				"quiescence": map[string]any{
					"windowsSetupComplete": true,
					"quiet":                len(busy) == 0,
					"busy":                 busy,
				},
			})
		case r.Method == http.MethodPost && r.URL.Path == "/v1/reboot":
			rebootHits.Add(1)
			readyAfterReboot = true
			w.WriteHeader(http.StatusAccepted)
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "delaySeconds": 0})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/ready":
			_ = json.NewEncoder(w).Encode(map[string]any{"ready": true})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(ts.Close)
	c := agent.Client{BaseURL: ts.URL, Token: "tok", Timeout: time.Second}

	pending := pendingServicingRebootReasons(&c)
	if len(pending) != 2 {
		t.Fatalf("pending=%v", pending)
	}
	t.Setenv("FENPOD_POST_SETUPCOMPLETE_REBOOT_SETTLE_SEC", "0")
	t.Setenv("FENPOD_POST_SETUPCOMPLETE_QUIET_WAIT_SEC", "2")
	t.Setenv("FENPOD_POST_SETUPCOMPLETE_MIN_QUIET_SEC", "0")
	t.Setenv("FENPOD_POST_SETUPCOMPLETE_SERVICING_QUIET_SEC", "0")
	t.Setenv("FENPOD_GUEST_REBOOT_MIN_UPTIME_SEC", "0")
	t.Setenv("FENPOD_GUEST_REBOOT_READY_STABLE_POLLS", "1")
	if err := drainPendingServicingReboot(&c, nil, "", "test-pkg"); err != nil {
		t.Fatal(err)
	}
	if rebootHits.Load() != 1 {
		t.Fatalf("rebootHits=%d infoHits=%d", rebootHits.Load(), infoHits.Load())
	}
	if got := pendingServicingRebootReasons(&c); len(got) != 0 {
		t.Fatalf("expected cleared pending, got %v", got)
	}
}

func TestDrainPendingServicingRebootNoopWhenQuiet(t *testing.T) {
	t.Setenv("FENPOD_SERVICING_REBOOT_DRAIN", "1")
	var rebootHits atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/reboot" {
			rebootHits.Add(1)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ready": true,
			"quiescence": map[string]any{
				"quiet": true,
				"busy":  []any{},
			},
		})
	}))
	t.Cleanup(ts.Close)
	c := agent.Client{BaseURL: ts.URL, Token: "tok"}
	if err := drainPendingServicingReboot(&c, nil, "", "noop"); err != nil {
		t.Fatal(err)
	}
	if rebootHits.Load() != 0 {
		t.Fatalf("must not reboot when quiet, hits=%d", rebootHits.Load())
	}
}

func TestHandleServicingRebootPass(t *testing.T) {
	t.Setenv("FENPOD_SERVICING_REBOOT_DRAIN", "1")
	t.Setenv("FENPOD_POST_SETUPCOMPLETE_REBOOT_SETTLE_SEC", "0")
	t.Setenv("FENPOD_POST_SETUPCOMPLETE_MIN_QUIET_SEC", "0")
	t.Setenv("FENPOD_POST_SETUPCOMPLETE_SERVICING_QUIET_SEC", "0")
	t.Setenv("FENPOD_POST_SETUPCOMPLETE_QUIET_WAIT_SEC", "2")
	t.Setenv("FENPOD_GUEST_REBOOT_MIN_UPTIME_SEC", "0")
	t.Setenv("FENPOD_GUEST_REBOOT_READY_STABLE_POLLS", "1")
	readyAfter := false
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/v1/info":
			busy := []any{"servicing reboot pending"}
			if readyAfter {
				busy = nil
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"ready":         true,
				"uptimeSeconds": 200,
				"quiescence":    map[string]any{"busy": busy, "quiet": len(busy) == 0},
			})
		case r.URL.Path == "/v1/reboot":
			readyAfter = true
			w.WriteHeader(http.StatusAccepted)
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
		case r.URL.Path == "/v1/ready":
			_ = json.NewEncoder(w).Encode(map[string]any{"ready": true})
		default:
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(ts.Close)
	c := agent.Client{BaseURL: ts.URL, Token: "tok", Timeout: time.Second}
	need, kind := false, ""
	run := agent.TaskRunResult{OK: false, ExitCode: 1}
	handled, msg := handleServicingRebootPass(&c, nil, "", "guest_script", "demoapp-dev-login", &need, &kind, run, 1, 3)
	if !handled || msg != "" {
		t.Fatalf("handled=%v msg=%q need=%v kind=%q", handled, msg, need, kind)
	}
	if !need || kind != "servicing-reboot-pending" {
		t.Fatalf("need=%v kind=%q", need, kind)
	}
}

func TestDrainPendingServicingRebootSoftRetries(t *testing.T) {
	t.Setenv("FENPOD_SERVICING_REBOOT_DRAIN", "1")
	// Force drain to fail: reboot-pending forever and quiet wait refuses? Simpler:
	// disable drain path by making Info return pending then reboot request fails.
	// Soft helper only cares about drainPendingServicingReboot error + attempt budget.
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/v1/info":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"ready": true,
				"quiescence": map[string]any{
					"busy": []any{"servicing reboot pending", "windows servicing (TiWorker)"},
				},
			})
		case r.URL.Path == "/v1/reboot":
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"error":"no"}`))
		default:
			_ = json.NewEncoder(w).Encode(map[string]any{"ready": true})
		}
	}))
	t.Cleanup(ts.Close)
	c := agent.Client{BaseURL: ts.URL, Token: "tok", Timeout: time.Second}
	t.Setenv("FENPOD_POST_SETUPCOMPLETE_QUIET_WAIT_SEC", "1")
	t.Setenv("FENPOD_POST_SETUPCOMPLETE_MIN_QUIET_SEC", "0")
	t.Setenv("FENPOD_POST_SETUPCOMPLETE_SERVICING_QUIET_SEC", "0")
	t.Setenv("FENPOD_POST_SETUPCOMPLETE_SERVICING_TIMEOUT_SEC", "1")
	t.Setenv("FENPOD_POST_SETUPCOMPLETE_REBOOT_ATTEMPTS", "1")
	t.Setenv("FENPOD_POST_SETUPCOMPLETE_REBOOT_HTTP_TIMEOUT_SEC", "1")

	msg, soft := drainPendingServicingRebootSoft(&c, nil, "", "ctx", "agent_task", "pkg", 0, 2)
	if msg == "" || !soft {
		t.Fatalf("want soft-retryable drain failure, msg=%q soft=%v", msg, soft)
	}
	msg2, soft2 := drainPendingServicingRebootSoft(&c, nil, "", "ctx", "agent_task", "pkg", 2, 2)
	if msg2 == "" || soft2 {
		t.Fatalf("last attempt must be fatal, msg=%q soft=%v", msg2, soft2)
	}
}

func TestServicingRebootDrainDisabled(t *testing.T) {
	t.Setenv("FENPOD_SERVICING_REBOOT_DRAIN", "0")
	var rebootHits atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/reboot" {
			rebootHits.Add(1)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ready": true,
			"quiescence": map[string]any{
				"busy": []any{"windows update reboot required"},
			},
		})
	}))
	t.Cleanup(ts.Close)
	c := agent.Client{BaseURL: ts.URL, Token: "tok"}
	if got := pendingServicingRebootReasons(&c); got != nil {
		t.Fatalf("disabled must return nil, got %v", got)
	}
	if err := drainPendingServicingReboot(&c, nil, "", "x"); err != nil {
		t.Fatal(err)
	}
	if rebootHits.Load() != 0 {
		t.Fatalf("hits=%d", rebootHits.Load())
	}
}
