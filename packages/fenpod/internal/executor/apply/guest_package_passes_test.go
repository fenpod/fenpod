package apply

import (
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod/internal/agent"
)

func TestRunGuestPackageWithPassesSuccess(t *testing.T) {
	t.Setenv("FENPOD_GUEST_PACKAGE_FAILURE_RETRIES", "0")
	t.Setenv("FENPOD_GUEST_SCRIPT_REBOOT_PASSES", "1")
	t.Setenv("FENPOD_SERVICING_REBOOT_DRAIN", "0")

	var calls atomic.Int32
	row := map[string]any{}
	got, errMsg := runGuestPackageWithPasses(guestPackagePassOpts{
		PackageID: "pkg-ok", Provider: "agent_task",
		LogLabel: "agent_task pkg-ok", Timeout: time.Second,
		OKMessage:    "ok done",
		FailFallback: func(run agent.TaskRunResult) string { return "fallback" },
		RunOnce: func() agent.TaskRunResult {
			calls.Add(1)
			return agent.TaskRunResult{OK: true, ExitCode: 0}
		},
	}, row)
	if errMsg != "" || got["status"] != "ok" || got["message"] != "ok done" {
		t.Fatalf("row=%v err=%q", got, errMsg)
	}
	if calls.Load() != 1 {
		t.Fatalf("calls=%d", calls.Load())
	}
}

func TestRunGuestPackageWithPassesSoftFailureThenOK(t *testing.T) {
	t.Setenv("FENPOD_GUEST_PACKAGE_FAILURE_RETRIES", "2")
	t.Setenv("FENPOD_GUEST_PACKAGE_FAILURE_RETRY_BACKOFF_SEC", "0")
	t.Setenv("FENPOD_GUEST_SCRIPT_REBOOT_PASSES", "1")
	t.Setenv("FENPOD_SERVICING_REBOOT_DRAIN", "0")

	var calls atomic.Int32
	row := map[string]any{}
	got, errMsg := runGuestPackageWithPasses(guestPackagePassOpts{
		PackageID: "pkg-soft", Provider: "guest_script",
		LogLabel: "guest_script pkg-soft", Timeout: time.Second,
		OKMessage: "guest_script finished",
		FailFallback: func(run agent.TaskRunResult) string {
			return "guest_script exit 1"
		},
		RunOnce: func() agent.TaskRunResult {
			n := calls.Add(1)
			if n == 1 {
				return agent.TaskRunResult{OK: false, ExitCode: 1, Error: "unexpected EOF"}
			}
			return agent.TaskRunResult{OK: true, ExitCode: 0}
		},
	}, row)
	if errMsg != "" || got["status"] != "ok" {
		t.Fatalf("row=%v err=%q", got, errMsg)
	}
	if calls.Load() != 2 {
		t.Fatalf("calls=%d", calls.Load())
	}
}

func TestRunGuestPackageWithPassesSoftFailureExhausts(t *testing.T) {
	t.Setenv("FENPOD_GUEST_PACKAGE_FAILURE_RETRIES", "1")
	t.Setenv("FENPOD_GUEST_PACKAGE_FAILURE_RETRY_BACKOFF_SEC", "0")
	t.Setenv("FENPOD_GUEST_SCRIPT_REBOOT_PASSES", "1")
	t.Setenv("FENPOD_SERVICING_REBOOT_DRAIN", "0")

	var calls atomic.Int32
	row := map[string]any{}
	got, errMsg := runGuestPackageWithPasses(guestPackagePassOpts{
		PackageID: "pkg-fail", Provider: "guest_url_catalog",
		LogLabel: "guest_url_catalog pkg-fail", Timeout: time.Second,
		OKMessage: "ok",
		FailFallback: func(run agent.TaskRunResult) string {
			return "catalog exit 1"
		},
		RunOnce: func() agent.TaskRunResult {
			calls.Add(1)
			return agent.TaskRunResult{OK: false, ExitCode: 1, Error: "boom"}
		},
	}, row)
	if got["status"] != "error" || !strings.Contains(errMsg, "boom") && !strings.Contains(errMsg, "catalog exit") {
		t.Fatalf("row=%v err=%q", got, errMsg)
	}
	// failAttempt 0 + 1 retry => 2 RunOnce calls when extraFails=1
	if calls.Load() != 2 {
		t.Fatalf("calls=%d", calls.Load())
	}
}

func TestRunGuestPackageWithPassesRebootPassLimitMessage(t *testing.T) {
	t.Setenv("FENPOD_GUEST_PACKAGE_FAILURE_RETRIES", "0")
	t.Setenv("FENPOD_GUEST_SCRIPT_REBOOT_PASSES", "1")
	t.Setenv("FENPOD_SERVICING_REBOOT_DRAIN", "0")

	row := map[string]any{}
	got, errMsg := runGuestPackageWithPasses(guestPackagePassOpts{
		PackageID: "pkg-301", Provider: "agent_task",
		LogLabel: "agent_task pkg-301", Timeout: time.Second,
		OKMessage: "ok",
		FailFallback: func(run agent.TaskRunResult) string {
			return "fallback"
		},
		RunOnce: func() agent.TaskRunResult {
			return agent.TaskRunResult{OK: false, ExitCode: agent.ExitCatalogReboot}
		},
	}, row)
	wantSub := "agent_task exit-301 (pkg-301) but retry limit reached (1 passes"
	if got["status"] != "error" || !strings.Contains(errMsg, wantSub) {
		t.Fatalf("row=%v err=%q want substring %q", got, errMsg, wantSub)
	}
}
