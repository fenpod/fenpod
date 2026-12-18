package taskpolicy

import "testing"

func TestContractSetupIsSubsetOfDefault(t *testing.T) {
	def := map[string]struct{}{}
	for _, tsk := range DefaultAllowedTasks {
		def[tsk] = struct{}{}
	}
	for _, tsk := range SetupAllowedTasks {
		if _, ok := def[tsk]; !ok {
			t.Fatalf("setup task %q not in default allow-list", tsk)
		}
	}
}

func TestContractResolveAllowed(t *testing.T) {
	got := ResolveAllowed("setup", nil)
	if len(got) != len(SetupAllowedTasks) {
		t.Fatalf("setup len=%d want=%d", len(got), len(SetupAllowedTasks))
	}
	custom := []string{"artifact.fetch"}
	got = ResolveAllowed("runtime", custom)
	if len(got) != 1 || got[0] != "artifact.fetch" {
		t.Fatalf("override got=%v", got)
	}
}

func TestContractAllowed(t *testing.T) {
	if !Allowed("artifact.fetch", nil) {
		t.Fatal("empty list should allow")
	}
	if !Allowed("fenpod.catalog-plan", DefaultAllowedTasks) {
		t.Fatal("catalog-plan should be allowed at runtime")
	}
	if Allowed("windows.winget-install", SetupAllowedTasks) {
		t.Fatal("winget-install should not be in setup profile")
	}
}
