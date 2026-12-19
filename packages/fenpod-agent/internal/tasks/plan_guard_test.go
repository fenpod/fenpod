package tasks

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/catalog"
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

func TestPlanGuardReturnsTheResultOfAJustFinishedRun(t *testing.T) {
	var g planGuard
	now := time.Now()
	release, _, _ := g.begin("run-1", now)
	release(TaskResult{Mode: TaskModeSync, OK: true, ExitCode: 0})

	rel, attach, busy := g.begin("run-1", now)
	if busy != "" || rel != nil || attach == nil {
		t.Fatalf("a re-post right after the end must get the finished result, not run again: busy=%q", busy)
	}
	res, ok := attach.wait(context.Background())
	if !ok || !res.OK {
		t.Fatalf("result: %+v", res)
	}
	// Another run starts normally, and the kept result is not given to it.
	if r2, a2, busy := g.begin("run-2", now); r2 == nil || a2 != nil || busy != "" {
		t.Fatalf("another run must start: busy=%q", busy)
	}
}

func TestPlanGuardKeepsNoResultThatAskedForARestart(t *testing.T) {
	var g planGuard
	now := time.Now()
	release, _, _ := g.begin("run-1", now)
	release(TaskResult{Mode: TaskModeSync, OK: true, ExitCode: catalog.CatalogRebootExit})
	if rel, attach, _ := g.begin("run-1", now); rel == nil || attach != nil {
		t.Fatal("after a restart request the same run must run again")
	}
}

func TestPlanGuardForgetsAnOldResult(t *testing.T) {
	var g planGuard
	release, _, _ := g.begin("run-1", time.Now())
	release(SyncOK(nil))
	if rel, attach, _ := g.begin("run-1", time.Now().Add(finishedRunKept+time.Minute)); rel == nil || attach != nil {
		t.Fatal("a result older than the keep time must not be reused")
	}
}
