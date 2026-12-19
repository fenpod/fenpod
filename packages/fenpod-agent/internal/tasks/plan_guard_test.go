package tasks

import (
	"strings"
	"testing"
	"time"
)

func TestPlanGuardAllowsOnePlanAtATime(t *testing.T) {
	var g planGuard
	start := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
	release, busy := g.begin("run-1", start)
	if busy != "" || release == nil {
		t.Fatalf("first plan must start: %q", busy)
	}
	_, busy = g.begin("run-2", start.Add(90*time.Second))
	if !strings.Contains(busy, "already running") || !strings.Contains(busy, "run-1") || !strings.Contains(busy, "1m30s") {
		t.Fatalf("second plan must be refused with the running one named: %q", busy)
	}
	release()
	if release2, busy := g.begin("run-3", start.Add(2*time.Minute)); busy != "" || release2 == nil {
		t.Fatalf("a plan must start once the first is done: %q", busy)
	}
}
