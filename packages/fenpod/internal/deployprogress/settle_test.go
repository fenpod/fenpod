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

// fakeGuestReads stands in for artifact.HostProgressReads.
type fakeGuestReads struct {
	started, answered atomic.Uint64
	serving           bool
}

func (f *fakeGuestReads) install(t *testing.T) {
	t.Helper()
	prev := GuestReads
	GuestReads = func() (uint64, uint64, bool) { return f.started.Load(), f.answered.Load(), f.serving }
	t.Cleanup(func() { GuestReads = prev })
}

func countSleeps(t *testing.T, onSleep func(n int)) *time.Duration {
	t.Helper()
	var total time.Duration
	n := 0
	prev := sleepFn
	sleepFn = func(d time.Duration) {
		total += d
		n++
		if onSleep != nil {
			onSleep(n)
		}
	}
	t.Cleanup(func() { sleepFn = prev })
	return &total
}

func terminalPublisher(t *testing.T) (*Publisher, string) {
	t.Helper()
	dir := t.TempDir()
	p := New("run-settle", progress.OperationApplyGuest, dir, "")
	p.BeginPhase(PhaseVerify, "done")
	p.Complete("project up complete")
	return p, filepath.Join(dir, "host-to-guest.json")
}

func TestQuiesceForGuestDoesNotWaitWhenNothingInTheGuestReads(t *testing.T) {
	reads := &fakeGuestReads{serving: true}
	reads.install(t)
	slept := countSleeps(t, nil)
	p, onDisk := terminalPublisher(t)
	if err := os.Remove(onDisk); err != nil {
		t.Fatal(err)
	}

	QuiesceForGuest(p)
	if *slept != 0 {
		t.Fatalf("waited %s for a guest that never read the progress", *slept)
	}
	if _, err := os.Stat(onDisk); err != nil {
		t.Fatalf("the final state must still be published: %v", err)
	}
}

func TestQuiesceForGuestEndsWhenTheGuestHasReadTheFinalState(t *testing.T) {
	reads := &fakeGuestReads{serving: true}
	reads.started.Store(41) // the tray has been polling during the run
	reads.answered.Store(41)
	reads.install(t)
	// The guest's next poll arrives after 0.7 s and is answered.
	slept := countSleeps(t, func(n int) {
		if n == 7 {
			reads.started.Store(42)
			reads.answered.Store(42)
		}
	})
	p, _ := terminalPublisher(t)

	QuiesceForGuest(p)
	if *slept != 700*time.Millisecond {
		t.Fatalf("waited %s, want 700ms (until the guest's read)", *slept)
	}
}

func TestQuiesceForGuestIgnoresAReadThatBeganBeforeThePublish(t *testing.T) {
	reads := &fakeGuestReads{serving: true}
	reads.started.Store(10) // read 10 began before the final publish...
	reads.answered.Store(9)
	reads.install(t)
	slept := countSleeps(t, func(n int) {
		if n == 1 {
			reads.answered.Store(10) // ...and is answered after it: may hold the old state
		}
	})
	p, _ := terminalPublisher(t)

	QuiesceForGuest(p)
	if *slept != GuestPollSettle {
		t.Fatalf("waited %s, want the full %s: no read began after the publish", *slept, GuestPollSettle)
	}
}

func TestQuiesceForGuestKeepsTheFixedWaitWhenAnotherProcessServes(t *testing.T) {
	reads := &fakeGuestReads{serving: false}
	reads.install(t)
	slept := countSleeps(t, nil)
	p, _ := terminalPublisher(t)

	QuiesceForGuest(p)
	if *slept != GuestPollSettle {
		t.Fatalf("waited %s, want %s", *slept, GuestPollSettle)
	}
}
