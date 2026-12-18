package projectup

import (
	"testing"

	"github.com/fenpod/fenpod/packages/fenpod/internal/automate"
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
