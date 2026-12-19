package tasks

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestPlanGuardAllowsOnePlanAtATime(t *testing.T) {
	var g planGuard
	start := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
	release, attach, busy := g.begin("run-1", start)
	if busy != "" || release == nil || attach != nil {
		t.Fatalf("first plan must start: %q", busy)
	}
	_, attach, busy = g.begin("run-2", start.Add(90*time.Second))
	if attach != nil || !strings.Contains(busy, "already running") || !strings.Contains(busy, "run-1") || !strings.Contains(busy, "1m30s") {
		t.Fatalf("second plan must be refused with the running one named: %q", busy)
	}
	release(SyncOK(nil))
	if release2, _, busy := g.begin("run-3", start.Add(2*time.Minute)); busy != "" || release2 == nil {
		t.Fatalf("a plan must start once the first is done: %q", busy)
	}
}

func TestPlanGuardSameRunAttaches(t *testing.T) {
	var g planGuard
	now := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
	release, _, _ := g.begin("run-1", now)
	rel2, attach, busy := g.begin("run-1", now.Add(time.Minute))
	if busy != "" || rel2 != nil || attach == nil {
		t.Fatalf("a re-post of the same run must attach: busy=%q", busy)
	}
	// An empty run id never attaches.
	if _, a, busy := g.begin("", now); a != nil || busy == "" {
		t.Fatalf("empty run id must be refused: %q", busy)
	}
	go release(TaskResult{Mode: TaskModeSync, OK: true, ExitCode: 301})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	res, ok := attach.wait(ctx)
	if !ok || res.ExitCode != 301 || !res.OK {
		t.Fatalf("attached re-post must get the running plan's result: %+v ok=%v", res, ok)
	}
	cctx, ccancel := context.WithCancel(context.Background())
	ccancel()
	r3, a2, _ := g.begin("run-x", now)
	if a2 != nil || r3 == nil {
		t.Fatal("guard must be free after release")
	}
	if _, a3, _ := g.begin("run-x", now); a3 == nil {
		t.Fatal("expected attach")
	} else if _, ok := a3.wait(cctx); ok {
		t.Fatal("wait must stop when the context ends")
	}
}
