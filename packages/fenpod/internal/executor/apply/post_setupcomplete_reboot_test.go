package apply

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod/internal/agent"
	"github.com/fenpod/fenpod/packages/fenpod/internal/qemu"
	"github.com/fenpod/fenpod/packages/fenpod/internal/qemu/vmscreenshot"
)

func TestEnsurePostSetupCompleteRebootOnce(t *testing.T) {
	t.Setenv("FENPOD_POST_SETUPCOMPLETE_REBOOT", "1")
	t.Setenv("FENPOD_POST_SETUPCOMPLETE_QUIET_WAIT_SEC", "5")
	t.Setenv("FENPOD_POST_SETUPCOMPLETE_MIN_QUIET_SEC", "0")
	t.Setenv("FENPOD_POST_SETUPCOMPLETE_REBOOT_SETTLE_SEC", "0")
	t.Setenv("FENPOD_POST_SETUPCOMPLETE_REBOOT_WAIT_SEC", "30")
	t.Setenv("FENPOD_GUEST_REBOOT_WAIT_MAX_ATTEMPTS", "5")
	t.Setenv("FENPOD_GUEST_REBOOT_WAIT_INTERVAL_SEC", "1")
	t.Setenv("FENPOD_GUEST_REBOOT_READY_STABLE_POLLS", "1")
	t.Setenv("FENPOD_GUEST_REBOOT_MIN_UPTIME_SEC", "0")

	var reboots atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/v1/info":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"ready": true, "uptimeSeconds": 300,
				"quiescence": map[string]any{
					"windowsSetupComplete": true,
					"quiet":                true,
					"quietForSeconds":      60,
					"busy":                 []any{},
				},
			})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/ready":
			_ = json.NewEncoder(w).Encode(map[string]any{"ready": true})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/health":
			w.WriteHeader(http.StatusOK)
		case r.Method == http.MethodPost && r.URL.Path == "/v1/reboot":
			reboots.Add(1)
			w.WriteHeader(http.StatusAccepted)
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "delaySeconds": 5})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(ts.Close)

	vmDir := t.TempDir()
	c := agent.Client{BaseURL: ts.URL, Token: "tok", Timeout: 2 * time.Second}
	if err := ensurePostSetupCompleteReboot(&c, vmDir); err != nil {
		t.Fatal(err)
	}
	if reboots.Load() != 1 {
		t.Fatalf("reboots=%d", reboots.Load())
	}
	marker := filepath.Join(vmDir, ".fenpod", postSetupCompleteRebootMarker)
	raw, err := os.ReadFile(marker)
	if err != nil {
		t.Fatal(err)
	}
	var data postSetupCompleteRebootMarkerData
	if err := json.Unmarshal(raw, &data); err != nil {
		t.Fatal(err)
	}
	if data.IssuedAt == "" || data.CompletedAt == "" {
		t.Fatalf("marker incomplete: %+v", data)
	}
	if err := ensurePostSetupCompleteReboot(&c, vmDir); err != nil {
		t.Fatal(err)
	}
	if reboots.Load() != 1 {
		t.Fatalf("second call must not reboot again, reboots=%d", reboots.Load())
	}
}

func TestEnsurePostSetupCompleteRebootResumeIssuedMarker(t *testing.T) {
	t.Setenv("FENPOD_POST_SETUPCOMPLETE_REBOOT", "1")
	t.Setenv("FENPOD_POST_SETUPCOMPLETE_REBOOT_SETTLE_SEC", "0")
	t.Setenv("FENPOD_POST_SETUPCOMPLETE_REBOOT_WAIT_SEC", "30")
	t.Setenv("FENPOD_GUEST_REBOOT_WAIT_INTERVAL_SEC", "1")
	t.Setenv("FENPOD_GUEST_REBOOT_READY_STABLE_POLLS", "1")
	t.Setenv("FENPOD_GUEST_REBOOT_MIN_UPTIME_SEC", "0")

	var reboots atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/v1/info":
			_ = json.NewEncoder(w).Encode(map[string]any{"ready": true, "uptimeSeconds": 300})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/ready":
			_ = json.NewEncoder(w).Encode(map[string]any{"ready": true})
		case r.Method == http.MethodPost && r.URL.Path == "/v1/reboot":
			reboots.Add(1)
			w.WriteHeader(http.StatusAccepted)
		default:
			w.WriteHeader(http.StatusOK)
		}
	}))
	t.Cleanup(ts.Close)

	vmDir := t.TempDir()
	marker := filepath.Join(vmDir, ".fenpod", postSetupCompleteRebootMarker)
	if err := writePostSetupCompleteRebootMarker(marker, time.Now().UTC().Format(time.RFC3339), time.Time{}); err != nil {
		t.Fatal(err)
	}
	c := agent.Client{BaseURL: ts.URL, Token: "tok", Timeout: 2 * time.Second}
	if err := ensurePostSetupCompleteReboot(&c, vmDir); err != nil {
		t.Fatal(err)
	}
	if reboots.Load() != 0 {
		t.Fatalf("issued marker must not reboot again, reboots=%d", reboots.Load())
	}
	raw, err := os.ReadFile(marker)
	if err != nil {
		t.Fatal(err)
	}
	var data postSetupCompleteRebootMarkerData
	if err := json.Unmarshal(raw, &data); err != nil {
		t.Fatal(err)
	}
	if data.CompletedAt == "" {
		t.Fatalf("expected completedAt after resume wait: %+v", data)
	}
}

func TestEnsurePostSetupCompleteRebootQMPFallback(t *testing.T) {
	t.Setenv("FENPOD_POST_SETUPCOMPLETE_REBOOT", "1")
	t.Setenv("FENPOD_POST_SETUPCOMPLETE_QUIET_WAIT_SEC", "5")
	t.Setenv("FENPOD_POST_SETUPCOMPLETE_MIN_QUIET_SEC", "0")
	t.Setenv("FENPOD_POST_SETUPCOMPLETE_REBOOT_SETTLE_SEC", "0")
	t.Setenv("FENPOD_POST_SETUPCOMPLETE_REBOOT_WAIT_SEC", "30")
	t.Setenv("FENPOD_POST_SETUPCOMPLETE_REBOOT_HTTP_TIMEOUT_SEC", "1")
	t.Setenv("FENPOD_POST_SETUPCOMPLETE_REBOOT_ATTEMPTS", "3")
	t.Setenv("FENPOD_GUEST_REBOOT_WAIT_INTERVAL_SEC", "1")
	t.Setenv("FENPOD_GUEST_REBOOT_READY_STABLE_POLLS", "1")
	t.Setenv("FENPOD_GUEST_REBOOT_MIN_UPTIME_SEC", "0")

	var reboots atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/v1/info":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"ready": true, "uptimeSeconds": 300,
				"quiescence": map[string]any{
					"windowsSetupComplete": true,
					"quiet":                true,
					"quietForSeconds":      60,
					"busy":                 []any{},
				},
			})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/ready":
			_ = json.NewEncoder(w).Encode(map[string]any{"ready": true})
		case r.Method == http.MethodPost && r.URL.Path == "/v1/reboot":
			reboots.Add(1)
			// Hung agent: hold the connection with no response so the client times out.
			// Closing it would be a connection reset, which must not fall through to QMP.
			hj, ok := w.(http.Hijacker)
			if !ok {
				t.Fatal("no hijacker")
			}
			conn, _, err := hj.Hijack()
			if err != nil {
				t.Fatal(err)
			}
			time.Sleep(8 * time.Second)
			_ = conn.Close()
		default:
			w.WriteHeader(http.StatusOK)
		}
	}))
	t.Cleanup(ts.Close)

	vmDir := t.TempDir()
	var ejectCalls, resetCalls atomic.Int32
	prevEject, prevAssert, prevReset := postSetupEjectInstallMedia, postSetupAssertMediaNotBootable, postSetupResetVM
	t.Cleanup(func() {
		postSetupEjectInstallMedia = prevEject
		postSetupAssertMediaNotBootable = prevAssert
		postSetupResetVM = prevReset
	})
	postSetupEjectInstallMedia = func(dir, reason string) error {
		if dir != vmDir {
			t.Fatalf("eject dir=%q", dir)
		}
		if reason == "" {
			t.Fatal("empty eject reason")
		}
		ejectCalls.Add(1)
		return nil
	}
	postSetupAssertMediaNotBootable = func(string) error { return nil }
	postSetupResetVM = func(dir string) error {
		if dir != vmDir {
			t.Fatalf("reset dir=%q", dir)
		}
		resetCalls.Add(1)
		return nil
	}

	c := agent.Client{BaseURL: ts.URL, Token: "tok", Timeout: 200 * time.Millisecond}
	if err := ensurePostSetupCompleteReboot(&c, vmDir); err != nil {
		t.Fatal(err)
	}
	if reboots.Load() < 2 {
		t.Fatalf("expected agent reboot retries, got %d", reboots.Load())
	}
	if ejectCalls.Load() != 1 || resetCalls.Load() != 1 {
		t.Fatalf("eject=%d reset=%d", ejectCalls.Load(), resetCalls.Load())
	}
	marker := filepath.Join(vmDir, ".fenpod", postSetupCompleteRebootMarker)
	raw, err := os.ReadFile(marker)
	if err != nil {
		t.Fatal(err)
	}
	var data postSetupCompleteRebootMarkerData
	if err := json.Unmarshal(raw, &data); err != nil {
		t.Fatal(err)
	}
	if data.CompletedAt == "" {
		t.Fatalf("expected completed marker after QMP fallback: %+v", data)
	}
}

func TestEnsurePostSetupCompleteRebootConnectionResetSkipsQMP(t *testing.T) {
	t.Setenv("FENPOD_POST_SETUPCOMPLETE_REBOOT", "1")
	t.Setenv("FENPOD_POST_SETUPCOMPLETE_QUIET_WAIT_SEC", "5")
	t.Setenv("FENPOD_POST_SETUPCOMPLETE_MIN_QUIET_SEC", "0")
	t.Setenv("FENPOD_POST_SETUPCOMPLETE_REBOOT_SETTLE_SEC", "0")
	t.Setenv("FENPOD_POST_SETUPCOMPLETE_REBOOT_WAIT_SEC", "30")
	t.Setenv("FENPOD_POST_SETUPCOMPLETE_REBOOT_HTTP_TIMEOUT_SEC", "1")
	t.Setenv("FENPOD_POST_SETUPCOMPLETE_REBOOT_ATTEMPTS", "3")
	t.Setenv("FENPOD_GUEST_REBOOT_WAIT_INTERVAL_SEC", "1")
	t.Setenv("FENPOD_GUEST_REBOOT_READY_STABLE_POLLS", "1")
	t.Setenv("FENPOD_GUEST_REBOOT_MIN_UPTIME_SEC", "0")

	var reboots atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/v1/info":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"ready": true, "uptimeSeconds": 300,
				"quiescence": map[string]any{"quiet": true, "busy": []any{}},
			})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/ready":
			_ = json.NewEncoder(w).Encode(map[string]any{"ready": true})
		case r.Method == http.MethodPost && r.URL.Path == "/v1/reboot":
			reboots.Add(1)
			hj, ok := w.(http.Hijacker)
			if !ok {
				t.Fatal("no hijacker")
			}
			conn, _, err := hj.Hijack()
			if err != nil {
				t.Fatal(err)
			}
			_ = conn.Close()
		default:
			w.WriteHeader(http.StatusOK)
		}
	}))
	t.Cleanup(ts.Close)

	vmDir := t.TempDir()
	var resetCalls atomic.Int32
	prevReset := postSetupResetVM
	t.Cleanup(func() { postSetupResetVM = prevReset })
	postSetupResetVM = func(string) error {
		resetCalls.Add(1)
		return nil
	}
	c := agent.Client{BaseURL: ts.URL, Token: "tok", Timeout: 200 * time.Millisecond}
	if err := ensurePostSetupCompleteReboot(&c, vmDir); err != nil {
		t.Fatal(err)
	}
	if reboots.Load() != 1 {
		t.Fatalf("reboots=%d", reboots.Load())
	}
	if resetCalls.Load() != 0 {
		t.Fatalf("QMP reset=%d", resetCalls.Load())
	}
}

func TestEnsurePostSetupCompleteRebootRefusesDuringServicing(t *testing.T) {
	t.Setenv("FENPOD_POST_SETUPCOMPLETE_REBOOT", "1")
	t.Setenv("FENPOD_POST_SETUPCOMPLETE_QUIET_WAIT_SEC", "1")
	t.Setenv("FENPOD_POST_SETUPCOMPLETE_MIN_QUIET_SEC", "0")
	t.Setenv("FENPOD_POST_SETUPCOMPLETE_SERVICING_QUIET_SEC", "30")
	t.Setenv("FENPOD_POST_SETUPCOMPLETE_SERVICING_TIMEOUT_SEC", "1")
	t.Setenv("FENPOD_POST_SETUPCOMPLETE_REBOOT_WAIT_SEC", "120")

	var reboots atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/v1/info":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"ready": true,
				"quiescence": map[string]any{
					"quiet": false,
					"busy":  []any{"windows servicing (TrustedInstaller) (trustedinstaller.exe)", "dism (dismhost.exe)"},
				},
			})
		case r.Method == http.MethodPost && r.URL.Path == "/v1/reboot":
			reboots.Add(1)
			w.WriteHeader(http.StatusAccepted)
		default:
			w.WriteHeader(http.StatusOK)
		}
	}))
	t.Cleanup(ts.Close)
	c := agent.Client{BaseURL: ts.URL, Token: "tok", Timeout: time.Second}
	err := ensurePostSetupCompleteReboot(&c, t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "refused while Windows servicing") {
		t.Fatalf("err=%v", err)
	}
	if reboots.Load() != 0 {
		t.Fatalf("reboots=%d", reboots.Load())
	}
}

func TestEnsurePostSetupCompleteRebootDisabled(t *testing.T) {
	t.Setenv("FENPOD_POST_SETUPCOMPLETE_REBOOT", "0")
	var reboots atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/reboot" {
			reboots.Add(1)
		}
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(ts.Close)
	c := agent.Client{BaseURL: ts.URL, Token: "tok"}
	if err := ensurePostSetupCompleteReboot(&c, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if reboots.Load() != 0 {
		t.Fatalf("reboots=%d", reboots.Load())
	}
}

func TestApplyGuestSkipsPostSetupCompleteWithoutVMDir(t *testing.T) {
	// Default-on must not break unit applies that have no vm dir / marker path.
	t.Setenv("FENPOD_POST_SETUPCOMPLETE_REBOOT", "1")
	t.Setenv("FENPOD_ARTIFACT_HTTP", "0")
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v1/tasks/fenpod.catalog-plan":
			w.WriteHeader(http.StatusAccepted)
			_ = json.NewEncoder(w).Encode(map[string]any{"mode": "async", "ok": true, "jobId": "j1"})
		case r.URL.Path == "/v1/jobs/j1":
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "complete", "exitCode": 0})
		case r.URL.Path == "/v1/reboot":
			t.Fatal("must not reboot without vm dir")
		default:
			if r.URL.Path == "/v1/jobs/j1/stdout" || r.URL.Path == "/v1/jobs/j1/stderr" {
				w.WriteHeader(http.StatusOK)
				return
			}
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(ts.Close)
	c := agent.Client{BaseURL: ts.URL, Token: "tok", Timeout: time.Second}
	res := ApplyGuestCatalogPlan(ApplyOptions{
		Client:   &c,
		SkipGate: true,
		Plan: map[string]any{
			"version": 1,
			"steps": []any{
				map[string]any{"package_id": "git", "provider": "winget", "install": map[string]any{"winget_id": "Git.Git"}},
			},
		},
		Timeout: time.Second,
	})
	if !res.OK {
		t.Fatalf("%+v", res)
	}
}

func TestWaitAfterPostSetupCompleteRebootColdRestartsStuckGuest(t *testing.T) {
	t.Setenv("FENPOD_GUEST_REBOOT_WAIT_INTERVAL_SEC", "1")
	t.Setenv("FENPOD_GUEST_REBOOT_READY_STABLE_POLLS", "1")
	t.Setenv("FENPOD_GUEST_REBOOT_MIN_UPTIME_SEC", "0")
	prevWait, prevRecover, prevRestart := postSetupRebootWait, postSetupRecoverAfter, postSetupColdRestart
	t.Cleanup(func() {
		postSetupRebootWait, postSetupRecoverAfter, postSetupColdRestart = prevWait, prevRecover, prevRestart
	})
	postSetupRebootWait = func() time.Duration { return 8 * time.Second }
	postSetupRecoverAfter = func() time.Duration { return 2 * time.Second }

	var restarted atomic.Bool
	postSetupColdRestart = func(string) (bool, string, error) {
		restarted.Store(true)
		return true, "screen phase=display_uninitialized", nil
	}
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !restarted.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		switch r.URL.Path {
		case "/v1/ready":
			_ = json.NewEncoder(w).Encode(map[string]any{"ready": true})
		case "/v1/info":
			_ = json.NewEncoder(w).Encode(map[string]any{"ready": true, "uptimeSeconds": 300})
		default:
			w.WriteHeader(http.StatusOK)
		}
	}))
	t.Cleanup(ts.Close)

	c := agent.Client{BaseURL: ts.URL, Token: "tok", Timeout: time.Second}
	if err := waitGuestAfterPostSetupCompleteReboot(&c, t.TempDir()); err != nil {
		t.Fatalf("cold restart should recover the stuck guest: %v", err)
	}
	if !restarted.Load() {
		t.Fatal("expected one cold restart")
	}
}

func TestColdRestartWhenScreenshotUnavailable(t *testing.T) {
	// Regression: from-scratch 2026-10-23 died waiting 30m because recovery refused
	// when screendump failed ("screenshot unavailable — refuse cold restart").
	prevCapture := postSetupCapture
	prevQuery := postSetupQueryRunState
	prevLoad := postSetupLoadSpec
	prevStop := postSetupStopVM
	prevStart := postSetupStartVM
	prevConfirm := postSetupConfirmDisk
	prevMark := postSetupMarkMediaGone
	prevRestore := postSetupRestoreRebootAction
	t.Cleanup(func() {
		postSetupCapture, postSetupQueryRunState = prevCapture, prevQuery
		postSetupLoadSpec, postSetupStopVM, postSetupStartVM = prevLoad, prevStop, prevStart
		postSetupConfirmDisk, postSetupMarkMediaGone = prevConfirm, prevMark
		postSetupRestoreRebootAction = prevRestore
	})
	postSetupQueryRunState = func(string) (string, error) { return "running", nil }
	postSetupCapture = func(string, string) vmscreenshot.Result {
		return vmscreenshot.Result{OK: false, Detail: "screendump timed out"}
	}
	var stops, starts atomic.Int32
	postSetupLoadSpec = func(string) (qemu.CreateVmSpec, error) {
		return qemu.CreateVmSpec{VMName: "test-vm"}, nil
	}
	postSetupStopVM = func(string, bool) error { stops.Add(1); return nil }
	postSetupStartVM = func(string) (string, error) { starts.Add(1); return "", nil }
	postSetupConfirmDisk = func(string) error { return nil }
	postSetupMarkMediaGone = func(string, string) error { return nil }
	postSetupRestoreRebootAction = func(string) error { return nil }

	ok, why, err := coldRestartStuckGuest(t.TempDir())
	if err != nil || !ok {
		t.Fatalf("ok=%v err=%v why=%s", ok, err, why)
	}
	if !strings.Contains(why, "screenshot unavailable") {
		t.Fatalf("why=%s", why)
	}
	if stops.Load() != 1 || starts.Load() != 1 {
		t.Fatalf("stops=%d starts=%d", stops.Load(), starts.Load())
	}
}

func TestUnfreezePausedPostSetupGuest(t *testing.T) {
	prevQuery, prevReset := postSetupQueryRunState, postSetupResetVM
	t.Cleanup(func() {
		postSetupQueryRunState, postSetupResetVM = prevQuery, prevReset
	})
	postSetupQueryRunState = func(string) (string, error) { return "shutdown", nil }
	var resets atomic.Int32
	postSetupResetVM = func(string) error { resets.Add(1); return nil }

	ok, why := unfreezePausedPostSetupGuest(t.TempDir())
	if !ok || resets.Load() != 1 {
		t.Fatalf("ok=%v resets=%d why=%s", ok, resets.Load(), why)
	}
	if !strings.Contains(why, "shutdown") {
		t.Fatalf("why=%s", why)
	}
}

func TestIssuePostSetupCompleteRebootRestoresAction(t *testing.T) {
	var restores atomic.Int32
	prevRestore := postSetupRestoreRebootAction
	t.Cleanup(func() { postSetupRestoreRebootAction = prevRestore })
	postSetupRestoreRebootAction = func(string) error {
		restores.Add(1)
		return nil
	}
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/reboot" {
			w.WriteHeader(http.StatusAccepted)
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "delaySeconds": 1})
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(ts.Close)
	c := agent.Client{BaseURL: ts.URL, Token: "tok", Timeout: time.Second}
	viaQMP, err := issuePostSetupCompleteReboot(&c, t.TempDir())
	if err != nil || viaQMP {
		t.Fatalf("viaQMP=%v err=%v", viaQMP, err)
	}
	if restores.Load() != 1 {
		t.Fatalf("restores=%d", restores.Load())
	}
}

func TestIssuePostSetupCompleteRebootContinuesSoftWhenRestoreFails(t *testing.T) {
	var restores, reboots atomic.Int32
	prevRestore := postSetupRestoreRebootAction
	t.Cleanup(func() { postSetupRestoreRebootAction = prevRestore })
	postSetupRestoreRebootAction = func(string) error {
		restores.Add(1)
		return fmt.Errorf("qmp set-action busy")
	}
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/reboot" {
			reboots.Add(1)
			w.WriteHeader(http.StatusAccepted)
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "delaySeconds": 1})
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(ts.Close)
	c := agent.Client{BaseURL: ts.URL, Token: "tok", Timeout: time.Second}
	viaQMP, err := issuePostSetupCompleteReboot(&c, t.TempDir())
	if err != nil || viaQMP {
		t.Fatalf("viaQMP=%v err=%v", viaQMP, err)
	}
	if restores.Load() != 3 || reboots.Load() != 1 {
		t.Fatalf("restores=%d reboots=%d (expect 3 restore retries then soft reboot)", restores.Load(), reboots.Load())
	}
}

func TestWaitAfterPostSetupCompleteRebootReportsRecoveryInError(t *testing.T) {
	t.Setenv("FENPOD_GUEST_REBOOT_WAIT_INTERVAL_SEC", "1")
	prevWait, prevRecover, prevRestart := postSetupRebootWait, postSetupRecoverAfter, postSetupColdRestart
	t.Cleanup(func() {
		postSetupRebootWait, postSetupRecoverAfter, postSetupColdRestart = prevWait, prevRecover, prevRestart
	})
	postSetupRebootWait = func() time.Duration { return 4 * time.Second }
	postSetupRecoverAfter = func() time.Duration { return 2 * time.Second }
	postSetupColdRestart = func(string) (bool, string, error) {
		return false, "", errString("stop VM x: boom")
	}
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	t.Cleanup(ts.Close)

	c := agent.Client{BaseURL: ts.URL, Token: "tok", Timeout: time.Second}
	err := waitGuestAfterPostSetupCompleteReboot(&c, t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "cold restart after 2s failed: stop VM x: boom") {
		t.Fatalf("err=%v", err)
	}
}

type errString string

func (e errString) Error() string { return string(e) }

func TestRestartWaitMessage(t *testing.T) {
	cases := map[string]string{
		`Get "http://127.0.0.1:18080/v1/ready": context deadline exceeded`: "Windows is restarting",
		"agent not ready after reboot":                                     "Windows is restarting",
		"":                                                                 "Windows is restarting",
		"Windows has been up 19s (need 30s)":                               "Windows has been up 19s (need 30s)",
		"guest ready (1 of 3 checks)":                                      "guest ready (1 of 3 checks)",
	}
	for in, want := range cases {
		if got := restartWaitMessage(in); got != want {
			t.Errorf("restartWaitMessage(%q) = %q, want %q", in, got, want)
		}
	}
}
