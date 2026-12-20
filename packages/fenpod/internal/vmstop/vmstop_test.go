package vmstop

import (
	"errors"
	"io"
	"testing"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod/internal/qemu"
)

// fakeVM is a guest that powers off a set time after it is asked to.
type fakeVM struct {
	now          time.Time
	offAt        time.Time // zero: never
	agentErr     error
	acpiErr      error
	agentCalls   int
	acpiCalls    int
	offAfter     time.Duration // delay from the request that Windows honours
	honoursAgent bool
	honoursACPI  bool
}

func (f *fakeVM) options(timeout time.Duration) Options {
	return Options{
		Timeout: timeout,
		Out:     io.Discard,
		inspect: func(string) (string, qemu.VMState, error) {
			if !f.offAt.IsZero() && !f.now.Before(f.offAt) {
				return "/vm", qemu.VMPoweroff, nil
			}
			return "/vm", qemu.VMRunning, nil
		},
		agentShutdown: func(string) error {
			f.agentCalls++
			if f.agentErr == nil && f.honoursAgent && f.offAt.IsZero() {
				f.offAt = f.now.Add(f.offAfter)
			}
			return f.agentErr
		},
		acpiPowerdown: func(string) error {
			f.acpiCalls++
			if f.acpiErr == nil && f.honoursACPI && f.offAt.IsZero() {
				f.offAt = f.now.Add(f.offAfter)
			}
			return f.acpiErr
		},
		poweroffOnOff: func(string) error { return nil },
		sleep:         func(d time.Duration) { f.now = f.now.Add(d) },
		now:           func() time.Time { return f.now },
	}
}

func TestGracefulUsesAgentAndWaitsForPowerOff(t *testing.T) {
	f := &fakeVM{now: time.Unix(1000, 0), honoursAgent: true, offAfter: 12 * time.Second}
	res, err := Graceful("vm", f.options(120*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if res.Method != MethodAgent || f.acpiCalls != 0 {
		t.Fatalf("want agent shutdown without the power button, got %+v acpi=%d", res, f.acpiCalls)
	}
	if res.Elapsed < 12*time.Second || res.Elapsed > 13*time.Second {
		t.Fatalf("elapsed %s", res.Elapsed)
	}
}

func TestGracefulFallsBackToPowerButtonForOldAgent(t *testing.T) {
	f := &fakeVM{now: time.Unix(1000, 0), agentErr: errors.New("404"), honoursACPI: true, offAfter: 20 * time.Second}
	res, err := Graceful("vm", f.options(120*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if res.Method != MethodACPI || f.acpiCalls != 1 {
		t.Fatalf("got %+v acpi=%d", res, f.acpiCalls)
	}
}

func TestGracefulNudgesWithPowerButtonHalfway(t *testing.T) {
	// The agent accepted the request but Windows ignores it; the power button works.
	f := &fakeVM{now: time.Unix(1000, 0), honoursACPI: true, offAfter: 5 * time.Second}
	res, err := Graceful("vm", f.options(60*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if res.Method != MethodAgent || f.acpiCalls != 1 {
		t.Fatalf("got %+v acpi=%d", res, f.acpiCalls)
	}
	if res.Elapsed < 35*time.Second || res.Elapsed > 36*time.Second {
		t.Fatalf("want power-off 5s after the nudge at 30s, got %s", res.Elapsed)
	}
}

func TestGracefulTimesOutWithoutKilling(t *testing.T) {
	f := &fakeVM{now: time.Unix(1000, 0)}
	_, err := Graceful("vm", f.options(30*time.Second))
	if !errors.Is(err, ErrTimeout) {
		t.Fatalf("want ErrTimeout, got %v", err)
	}
}

func TestGracefulFailsWhenNothingCanAskTheGuest(t *testing.T) {
	f := &fakeVM{now: time.Unix(1000, 0), agentErr: errors.New("no agent"), acpiErr: errors.New("no qmp")}
	if _, err := Graceful("vm", f.options(30*time.Second)); err == nil || errors.Is(err, ErrTimeout) {
		t.Fatalf("want an immediate error, got %v", err)
	}
}

func TestGracefulOnStoppedVM(t *testing.T) {
	f := &fakeVM{now: time.Unix(1000, 0), offAt: time.Unix(1, 0)}
	res, err := Graceful("vm", f.options(30*time.Second))
	if err != nil || res.Method != MethodNotRunning || f.agentCalls != 0 {
		t.Fatalf("got %+v err=%v", res, err)
	}
}

func TestGracefulWaitsForWindowsUpdateByDefault(t *testing.T) {
	// Windows Update held the shutdown for longer than the old two-minute limit.
	f := &fakeVM{now: time.Unix(1000, 0), honoursAgent: true, offAfter: 5 * time.Minute}
	res, err := Graceful("vm", f.options(0))
	if err != nil {
		t.Fatal(err)
	}
	if res.Elapsed < 5*time.Minute || f.acpiCalls != 1 {
		t.Fatalf("got %+v acpi=%d", res, f.acpiCalls)
	}
}
