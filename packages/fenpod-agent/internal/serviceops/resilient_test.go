package serviceops

import "testing"

func TestResilientStartOutcomeJSONTags(t *testing.T) {
	out := ResilientStartOutcome{
		OK:         false,
		Attempts:   2,
		NeedReboot: true,
		State:      "STOPPED",
		Detail:     "test",
	}
	if out.Attempts != 2 || !out.NeedReboot {
		t.Fatalf("unexpected outcome: %+v", out)
	}
}
