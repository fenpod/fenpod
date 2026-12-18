package observability

import (
	"strings"
	"testing"
	"time"
)

func TestBeginAndWaitingOn(t *testing.T) {
	tr := NewTracker(10)
	end := tr.BeginTask("fenpod.catalog-plan")
	tr.SetWaitingOn("winget.exe install Git.Git")
	cur := tr.Current()
	if !cur.Active || cur.WaitingOn == "" {
		t.Fatalf("activity=%+v", cur)
	}
	tr.Annotate("Build.ps1")
	if got := tr.Current().Detail; got != "Build.ps1" {
		t.Fatalf("detail=%q", got)
	}
	tr.SetLogTail("Installing workload")
	if got := tr.Current().LogTail; got != "Installing workload" {
		t.Fatalf("logTail=%q", got)
	}
	if tr.Current().WaitingOn != "winget.exe install Git.Git" {
		t.Fatal("log tail replaced the command")
	}
	tr.ClearLogTail()
	if tr.Current().LogTail != "" {
		t.Fatal("expected log tail cleared")
	}
	tr.SetStep("2/5 copy files")
	if got := tr.Current().Step; got != "2/5 copy files" {
		t.Fatalf("step=%q", got)
	}
	tr.ClearWaitingOn()
	if tr.Current().WaitingOn != "" {
		t.Fatal("expected waiting cleared")
	}
	tr.SetTiming(90*time.Second, 10*time.Minute, 40*time.Minute, 48*time.Minute, true, true)
	if got := tr.Current().TimingLabel(); got != "Elapsed 1m 30s · this step about 10m 00s left · plan about 48m 00s left" {
		t.Fatalf("timing=%q", got)
	}
	tr.SetTiming(50*time.Minute, 0, 40*time.Minute, 8*time.Minute, true, true)
	if got := tr.Current().TimingLabel(); !strings.Contains(got, "past its usual 40m 00s") {
		t.Fatalf("overrun timing=%q", got)
	}
	newer := time.Now()
	tr.SetLogTailAt("from stdout", newer)
	tr.SetLogTailAt("stale vendor log", newer.Add(-time.Second))
	if got := tr.Current().LogTail; got != "from stdout" {
		t.Fatalf("stale tail won: %q", got)
	}
	end()
	if tr.Current().Active {
		t.Fatal("expected idle after end")
	}
}

func TestRecordHTTPRing(t *testing.T) {
	tr := NewTracker(3)
	for i := 0; i < 5; i++ {
		tr.RecordHTTP("GET", "/v1/info", 200, time.Millisecond, "")
	}
	recent := tr.RecentHTTP(10)
	if len(recent) != 3 {
		t.Fatalf("len=%d want 3", len(recent))
	}
}

func TestSetDeployProgressMergeLocalTaskPct(t *testing.T) {
	tr := NewTracker(10)
	end := tr.BeginTask("fenpod.catalog-plan")
	defer end()
	tr.SetWaitingOn("winget.exe")
	tr.SetDeployProgress(DeployProgressView{
		OverallPct: 42,
		TaskPct:    10,
		Phase:      "guest-packages",
		PhaseIndex: 4,
		PhaseCount: 6,
		TaskLabel:  "enable-iis",
		TaskStatus: "running",
		Operation:  "from-scratch",
		Message:    "installing",
	}, 67)
	cur := tr.Current()
	if cur.Progress == nil {
		t.Fatal("expected progress")
	}
	if cur.Progress.OverallPct != 42 {
		t.Fatalf("overall=%d", cur.Progress.OverallPct)
	}
	if cur.Progress.PhaseIndex != 4 || cur.Progress.PhaseCount != 6 {
		t.Fatalf("phase %d/%d", cur.Progress.PhaseIndex, cur.Progress.PhaseCount)
	}
	if cur.Progress.TaskPct != 67 {
		t.Fatalf("task=%d want local override 67", cur.Progress.TaskPct)
	}
	if cur.Progress.TaskStatus != "waiting" {
		t.Fatalf("status=%s want waiting (WaitingOn set)", cur.Progress.TaskStatus)
	}
	tr.ClearWaitingOn()
	tr.SetLocalTaskPct(80, "next-pkg")
	cur = tr.Current()
	if cur.Progress.TaskPct != 80 || cur.Progress.TaskLabel != "next-pkg" {
		t.Fatalf("%+v", cur.Progress)
	}
	if cur.Progress.TaskStatus != "running" {
		t.Fatalf("status=%s after clear wait", cur.Progress.TaskStatus)
	}
	tr.ClearDeployProgress()
	cur = tr.Current()
	if cur.Progress != nil {
		t.Fatalf("expected progress cleared, got %+v", cur.Progress)
	}
}
