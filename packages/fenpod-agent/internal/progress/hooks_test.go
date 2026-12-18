package progress

import (
	"testing"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/jobs"
)

func TestHookProgressDisabledForPowerShell(t *testing.T) {
	req := jobs.CreateRequest{Command: []string{"powershell.exe", "-Command", "1"}}
	if HookProgressEnabled(req) {
		t.Fatal("expected hooks disabled for PowerShell")
	}
}

func TestHookProgressOptInForPowerShell(t *testing.T) {
	req := jobs.CreateRequest{
		Command: []string{"powershell.exe"},
		Env:     map[string]string{"FENPOD_AGENT_HOOK_PROGRESS": "1"},
	}
	if !HookProgressEnabled(req) {
		t.Fatal("expected opt-in hooks for PowerShell")
	}
}

func TestHookProgressEnabledForNative(t *testing.T) {
	req := jobs.CreateRequest{Command: []string{"winget.exe", "install", "foo"}}
	if !HookProgressEnabled(req) {
		t.Fatal("expected hooks for native executable")
	}
}
