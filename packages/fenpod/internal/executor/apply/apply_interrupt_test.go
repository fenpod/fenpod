package apply

import (
	"testing"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod/internal/agent"
)

func TestCatalogPlanInterrupted(t *testing.T) {
	cases := []struct {
		name string
		task agent.TaskRunResult
		want bool
	}{
		{name: "exitMinusOne", task: agent.TaskRunResult{ExitCode: -1}, want: true},
		{name: "stale", task: agent.TaskRunResult{Error: "agent restarted while job was in-flight (stale persisted status)"}, want: true},
		{name: "unreachable", task: agent.TaskRunResult{Stderr: "agent unreachable while job was in-flight (agent may have restarted)"}, want: true},
		{name: "notFound", task: agent.TaskRunResult{Error: "job not found", Stderr: "agent job job-1 not found while polling"}, want: true},
		{name: "plainFail", task: agent.TaskRunResult{ExitCode: 1, Error: "installer exit 1"}, want: false},
		{name: "timeout124", task: agent.TaskRunResult{ExitCode: 124, Error: "agent task job timed out"}, want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := catalogPlanInterrupted(tc.task); got != tc.want {
				t.Fatalf("got %v want %v", got, tc.want)
			}
		})
	}
}

func TestGuestPackageNeedsRebootPass(t *testing.T) {
	cases := []struct {
		name     string
		task     agent.TaskRunResult
		wantNeed bool
		wantKind string
	}{
		{name: "exit301", task: agent.TaskRunResult{ExitCode: 301, OK: true}, wantNeed: true, wantKind: "exit-301"},
		{name: "interrupt", task: agent.TaskRunResult{ExitCode: -1, Error: "agent unreachable while job was in-flight"}, wantNeed: true, wantKind: "agent-interrupt"},
		{name: "ok", task: agent.TaskRunResult{ExitCode: 0, OK: true}, wantNeed: false},
		{name: "fail1", task: agent.TaskRunResult{ExitCode: 1, Error: "DISM failed"}, wantNeed: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			need, kind := guestPackageNeedsRebootPass(tc.task)
			if need != tc.wantNeed || kind != tc.wantKind {
				t.Fatalf("need=%v kind=%q want need=%v kind=%q", need, kind, tc.wantNeed, tc.wantKind)
			}
		})
	}
}

func TestCatalogPlanOwnRunBusy(t *testing.T) {
	busy := "a software install is already running in this VM (run r-1), started 2m0s ago; wait for it to finish, or restart the VM to stop it"
	cases := []struct {
		name  string
		task  agent.TaskRunResult
		runID string
		want  bool
	}{
		{"own run", agent.TaskRunResult{ExitCode: 75, Error: busy}, "r-1", true},
		{"other run", agent.TaskRunResult{ExitCode: 75, Error: busy}, "r-2", false},
		{"no run id", agent.TaskRunResult{ExitCode: 75, Error: busy}, "", false},
		{"other exit", agent.TaskRunResult{ExitCode: 1, Error: busy}, "r-1", false},
	}
	for _, tc := range cases {
		if got := catalogPlanOwnRunBusy(tc.task, tc.runID); got != tc.want {
			t.Errorf("%s: got %v want %v", tc.name, got, tc.want)
		}
	}
}

func TestCatalogPlanBusyWait(t *testing.T) {
	cases := []struct {
		name             string
		elapsed, timeout time.Duration
		want             time.Duration
		ok               bool
	}{
		{"start", 0, 30 * time.Minute, catalogPlanBusyPoll, true},
		{"long plan past interrupt budget", 10 * time.Minute, 30 * time.Minute, catalogPlanBusyPoll, true},
		{"near timeout", 30*time.Minute - 5*time.Second, 30 * time.Minute, 5 * time.Second, true},
		{"timeout used up", 30 * time.Minute, 30 * time.Minute, 0, false},
		{"no timeout", 0, 0, 0, false},
	}
	for _, tc := range cases {
		got, ok := catalogPlanBusyWait(tc.elapsed, tc.timeout)
		if got != tc.want || ok != tc.ok {
			t.Errorf("%s: got (%s,%v) want (%s,%v)", tc.name, got, ok, tc.want, tc.ok)
		}
	}
}
