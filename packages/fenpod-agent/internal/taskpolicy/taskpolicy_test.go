package taskpolicy_test

import (
	"testing"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/taskpolicy"
)

func TestResolveAllowedSetupProfile(t *testing.T) {
	got := taskpolicy.ResolveAllowed("setup", nil)
	if len(got) != len(taskpolicy.SetupAllowedTasks) {
		t.Fatalf("setup allow-list len=%d want=%d", len(got), len(taskpolicy.SetupAllowedTasks))
	}
}

func TestResolveAllowedExplicitOverride(t *testing.T) {
	custom := []string{"artifact.fetch"}
	got := taskpolicy.ResolveAllowed("runtime", custom)
	if len(got) != 1 || got[0] != "artifact.fetch" {
		t.Fatalf("got=%v", got)
	}
}

func TestKnownProvidersCount(t *testing.T) {
	if len(taskpolicy.DefaultAllowedTasks) < 10 {
		t.Fatalf("unexpected default allow-list: %d", len(taskpolicy.DefaultAllowedTasks))
	}
}
