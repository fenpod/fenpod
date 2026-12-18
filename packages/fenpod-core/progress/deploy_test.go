package progress

import (
	"encoding/json"
	"testing"
)

func TestParseDeployProgress(t *testing.T) {
	raw := []byte(`{
		"schema":1,
		"run_id":"r1",
		"operation":"from-scratch",
		"phase":"wait-guest",
		"phase_index":1,
		"phase_count":6,
		"overall_percent":30,
		"task_id":"wait-guest",
		"task_label":"Waiting for agent",
		"task_percent":40,
		"task_status":"waiting",
		"message":"polling /v1/ready",
		"updated_at":"2026-10-14T12:00:00Z"
	}`)
	dp, err := ParseDeployProgress(raw)
	if err != nil {
		t.Fatal(err)
	}
	if err := dp.Validate(); err != nil {
		t.Fatal(err)
	}
	if dp.OverallPct != 30 || dp.TaskPct != 40 || dp.Operation != OperationFromScratch {
		t.Fatalf("%+v", dp)
	}
	if !IsDeployProgressJSON(raw) {
		t.Fatal("expected deploy snapshot detection")
	}
	evRaw := []byte(`{"schema":1,"seq":1,"run_id":"r1","status":"running","message":"x"}`)
	if IsDeployProgressJSON(evRaw) {
		t.Fatal("event must not look like deploy progress")
	}
}

func TestDeployProgressRejectsBadPct(t *testing.T) {
	dp := DeployProgress{RunID: "r", OverallPct: 101, TaskStatus: TaskStatusRunning}
	if err := dp.Validate(); err == nil {
		t.Fatal("expected range error")
	}
}

func TestDeployProgressTerminal(t *testing.T) {
	if (DeployProgress{TaskStatus: TaskStatusRunning}).Terminal() {
		t.Fatal("running is not terminal")
	}
	if (DeployProgress{TaskStatus: TaskStatusWaiting}).Terminal() {
		t.Fatal("waiting is not terminal")
	}
	if !(DeployProgress{TaskStatus: TaskStatusOK}).Terminal() {
		t.Fatal("ok is terminal")
	}
	if !(DeployProgress{TaskStatus: TaskStatusError}).Terminal() {
		t.Fatal("error is terminal")
	}
	if !(DeployProgress{TaskStatus: TaskStatusOK, OverallPct: 100}).Succeeded() {
		t.Fatal("ok@100 succeeded")
	}
	if (DeployProgress{TaskStatus: TaskStatusOK, OverallPct: 99}).Succeeded() {
		t.Fatal("ok@99 is not succeeded")
	}
	if (DeployProgress{TaskStatus: TaskStatusError, OverallPct: 100}).Succeeded() {
		t.Fatal("error is not succeeded")
	}
}

func TestDeployProgressRoundTrip(t *testing.T) {
	dp := DeployProgress{
		Schema: DeployProgressSchema, RunID: "run", Operation: OperationApplyGuest,
		Phase: "catalog-plan", PhaseIndex: 0, PhaseCount: 3,
		OverallPct: 10, TaskPct: 50, TaskStatus: TaskStatusRunning,
		Message: "ace-32", UpdatedAt: NowRFC3339(),
	}
	raw, err := json.Marshal(dp)
	if err != nil {
		t.Fatal(err)
	}
	got, err := ParseDeployProgress(raw)
	if err != nil {
		t.Fatal(err)
	}
	if got.Message != "ace-32" || got.Operation != OperationApplyGuest {
		t.Fatalf("%+v", got)
	}
}
