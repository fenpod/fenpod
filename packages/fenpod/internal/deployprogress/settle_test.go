package deployprogress

import (
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod-core/progress"
)

func TestGuestPollSettleCoversMultipleGuestPolls(t *testing.T) {
	if GuestPollSettle < 3*GuestPollInterval {
		t.Fatalf("GuestPollSettle=%s want >= %s", GuestPollSettle, 3*GuestPollInterval)
	}
	if GuestPollInterval != 2*time.Second {
		t.Fatalf("GuestPollInterval=%s must match agent deployProgressPollInterval", GuestPollInterval)
	}
}

func TestQuiesceForGuestRepublishesTerminal(t *testing.T) {
	var sleeps atomic.Int32
	prev := sleepFn
	sleepFn = func(d time.Duration) {
		if d != GuestPollInterval {
			t.Errorf("sleep %s want %s", d, GuestPollInterval)
		}
		sleeps.Add(1)
	}
	defer func() { sleepFn = prev }()

	dir := t.TempDir()
	p := New("run-settle", progress.OperationApplyGuest, dir, "")
	p.BeginPhase(PhaseVerify, "done")
	p.Complete("project up complete")

	QuiesceForGuest(p)
	if got := sleeps.Load(); got != int32(GuestPollRepublishCount) {
		t.Fatalf("sleeps=%d want %d", got, GuestPollRepublishCount)
	}
	onDisk := filepath.Join(dir, "host-to-guest.json")
	body, err := os.ReadFile(onDisk)
	if err != nil {
		t.Fatal(err)
	}
	got, err := progress.ParseDeployProgress(body)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Succeeded() || !got.Terminal() {
		t.Fatalf("on-disk snapshot: %+v", got)
	}
	snap := p.Snapshot()
	if !snap.Succeeded() {
		t.Fatalf("snapshot not succeeded: %+v", snap)
	}
	if snap.ETASeconds != 0 {
		t.Fatalf("terminal ETA must be 0, got %d", snap.ETASeconds)
	}
}

func TestQuiesceForGuestNilPublisherStillHolds(t *testing.T) {
	var sleeps atomic.Int32
	prev := sleepFn
	sleepFn = func(time.Duration) { sleeps.Add(1) }
	defer func() { sleepFn = prev }()
	QuiesceForGuest(nil)
	if sleeps.Load() != int32(GuestPollRepublishCount) {
		t.Fatalf("sleeps=%d", sleeps.Load())
	}
}
