package resume

import (
	"testing"

	"github.com/fenpod/fenpod/packages/fenpod/internal/qemu"
)

func TestRecommendAbsent(t *testing.T) {
	rec := Recommend(Snapshot{QEMUAvailable: true, VMExists: false})
	if rec.Action != "create-vm" {
		t.Fatalf("%+v", rec)
	}
}

func TestRecommendRunningReady(t *testing.T) {
	ok := true
	rec := Recommend(Snapshot{
		QEMUAvailable: true, VMExists: true, VMRunning: true, GuestPingOK: &ok, VMName: "demo",
	})
	if rec.Action != "automate" || rec.AutomateKW["skip_create"] != true {
		t.Fatalf("%+v", rec)
	}
}

func TestCollectPoweroff(t *testing.T) {
	res := Collect(Options{
		VMName:     "demo",
		ProbeGuest: true,
		Inspect: func(string) (string, qemu.VMState, error) {
			return "/tmp/demo", qemu.VMPoweroff, nil
		},
		LookPath: func(string) (string, error) { return "/bin/qemu-system-aarch64", nil },
	})
	if !res.OK || !res.Snapshot.VMExists || res.Snapshot.VMRunning {
		t.Fatalf("%+v", res)
	}
	if res.Recommendation.Action != "automate" {
		t.Fatalf("%+v", res.Recommendation)
	}
}
