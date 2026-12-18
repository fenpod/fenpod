package env

import (
	"testing"
)

func TestGuestHarnessArtifactBaseDefault(t *testing.T) {
	t.Setenv("FENPOD_GUEST_REPO_ROOT", "")
	t.Setenv("FENPOD_REPO_ROOT", "")
	t.Setenv("FENPOD_QEMU_GUEST_REPO_ROOT", "")
	t.Setenv("FENPOD_ARTIFACT_HTTP_PORT", "")
	t.Setenv("FENPOD_ARTIFACT_HTTP_GUEST_HOST", "")
	got := GuestHarnessArtifactBase()
	want := ArtifactHTTPBaseURLLabel()
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
	if got != "http://10.0.2.2:18765/harness" {
		t.Fatalf("default base %q", got)
	}
}

func TestGuestHarnessArtifactBaseOverride(t *testing.T) {
	t.Setenv("FENPOD_GUEST_REPO_ROOT", "http://10.0.2.2:19999/harness")
	if got := GuestHarnessArtifactBase(); got != "http://10.0.2.2:19999/harness" {
		t.Fatalf("got %q", got)
	}
}

func TestAgentTaskDefaults(t *testing.T) {
	t.Setenv("FENPOD_AGENT_USE_TASKS", "")
	if !AgentUseTasks() {
		t.Fatal("tasks should default on")
	}
	if AgentTasksFallbackEnabled() {
		t.Fatal("fallback must stay off after §18.3")
	}
	t.Setenv("FENPOD_AGENT_USE_TASKS", "0")
	if AgentUseTasks() {
		t.Fatal("explicit off")
	}
}

func TestDefaultVMNameOverride(t *testing.T) {
	t.Setenv("VM_NAME", "custom-vm")
	if DefaultVMName() != "custom-vm" {
		t.Fatalf("%s", DefaultVMName())
	}
}

func TestPlainOutputNOColorAndFenpodPlain(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	t.Setenv("FENPOD_PLAIN", "")
	t.Setenv("FENPOD_PLAIN_OUTPUT", "")
	if PlainOutput() {
		t.Fatal("expected color allowed")
	}
	t.Setenv("NO_COLOR", "1")
	if !PlainOutput() {
		t.Fatal("NO_COLOR")
	}
	t.Setenv("NO_COLOR", "")
	t.Setenv("FENPOD_PLAIN", "1")
	if !PlainOutput() {
		t.Fatal("FENPOD_PLAIN")
	}
}
