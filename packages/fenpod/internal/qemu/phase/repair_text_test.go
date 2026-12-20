package phase

import (
	"path/filepath"
	"testing"
)

const repairReference = "../../../share/install-phase-templates/en/win11-client-arm64/automatic_repair/reference.png"

// Installed programs do not find the reference images, so both ways must be right.
func withAndWithoutTemplates(t *testing.T, check func(t *testing.T)) {
	t.Helper()
	UserTemplatesRootOverride = filepath.Join(t.TempDir(), "none")
	t.Cleanup(func() { UserTemplatesRootOverride = "" })
	t.Run("templates", check)
	t.Run("no templates", func(t *testing.T) {
		t.Setenv("FENPOD_INSTALL_PHASE_TEMPLATES", filepath.Join(t.TempDir(), "missing"))
		check(t)
	})
}

// boot_spinner.png is a real install at 94% that was stopped as "Automatic Repair".
func TestNormalWindowsStartIsNotARepair(t *testing.T) {
	withAndWithoutTemplates(t, func(t *testing.T) {
		for _, name := range []string{"boot_spinner", "boot_devices_ready", "boot_please_wait"} {
			m := ClassifyPNG(filepath.Join("testdata", name+".png"), "en", "win11-client-arm64")
			policy := HandoffPolicyForPhase(m.Phase)
			if policy.AbortSetup || policy.PreferSoftEject {
				t.Errorf("%s: %s by %s (%.2f) would disturb a healthy install", name, m.Phase, m.Method, m.Confidence)
			}
		}
	})
}

func TestRepairScreenIsRecognised(t *testing.T) {
	withAndWithoutTemplates(t, func(t *testing.T) {
		for _, path := range []string{repairReference, "testdata/repair_1024x768.png"} {
			if m := ClassifyPNG(path, "en", "win11-client-arm64"); m.Phase != PhaseAutomaticRepair {
				t.Errorf("%s: %s by %s (%.2f)", path, m.Phase, m.Method, m.Confidence)
			}
		}
	})
}
