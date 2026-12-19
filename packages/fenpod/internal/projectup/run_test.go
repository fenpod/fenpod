package projectup

import (
	"errors"
	"fmt"
	"testing"

	"github.com/fenpod/fenpod/packages/fenpod/internal/automate"
	"github.com/fenpod/fenpod/packages/fenpod/internal/executor/apply"
	"github.com/fenpod/fenpod/packages/fenpod/internal/qemu"
)

func TestProjectUpDryRunVMOnly(t *testing.T) {
	// Dry-run never touches hardware; nested automate dry-run succeeds.
	res := Run(Options{DryRun: true, VMOnly: true, VMName: "demo"})
	if !res.OK || res.Status != "dry_run" {
		t.Fatalf("%+v", res)
	}
	if res.Automate.Status != "dry_run" {
		t.Fatalf("%+v", res.Automate)
	}
	_ = automate.Step{}
	_ = qemu.VMRunning
}

func TestProjectUpPropagatesAutomateFailure(t *testing.T) {
	res := Run(Options{
		DryRun: false, VMOnly: true, FromScratch: true, VMName: "x",
	})
	if res.OK || res.Status != "automate_failed" {
		t.Fatalf("%+v", res)
	}
}

func TestSaveInstallOptional(t *testing.T) {
	saveErr := errors.New("post-SetupComplete reboot refused while Windows servicing is active")
	cases := []struct {
		name            string
		saveErr, ready  error
		wantErr         bool
		wantReadyCalled bool
		wantStableWait  bool
	}{
		{"saved", nil, nil, false, false, false},
		{"save refused, VM ready: warning only", saveErr, nil, false, true, false},
		{"save failed, VM not back: error", saveErr, errors.New("agent down"), true, true, false},
		{"shutdown requested, still powering off: error even if agent answers",
			fmt.Errorf("restart after saving the Windows install: %w", fmt.Errorf("still running: %w", apply.ErrShutdownUnfinished)),
			nil, true, false, false},
		{"not ready after reboot, then stable: warning only",
			fmt.Errorf("guest not ready after post-SetupComplete reboot: x (%w)", apply.ErrRestartIssued),
			nil, false, true, true},
		{"not ready after reboot, not stable: error",
			fmt.Errorf("guest not ready after post-SetupComplete reboot: x (%w)", apply.ErrRestartIssued),
			errors.New("flapping"), true, true, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pe, pr := ensureInstallSave, vmReadyAfterSave
			t.Cleanup(func() { ensureInstallSave, vmReadyAfterSave = pe, pr })
			readyCalled, stable := false, false
			ensureInstallSave = func(string, bool) error { return tc.saveErr }
			vmReadyAfterSave = func(_ string, afterRestart bool) error { readyCalled, stable = true, afterRestart; return tc.ready }
			err := saveInstallOptional("/vm")
			if (err != nil) != tc.wantErr || readyCalled != tc.wantReadyCalled || stable != tc.wantStableWait {
				t.Fatalf("err=%v readyCalled=%v stable=%v", err, readyCalled, stable)
			}
		})
	}
}
