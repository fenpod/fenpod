package ospolicy

import (
	"runtime"
	"testing"
)

func TestTargetGuestOS(t *testing.T) {
	if TargetGuestOS != "windows" {
		t.Fatalf("target=%q", TargetGuestOS)
	}
}

func TestRequireTargetHostMatchesGOOS(t *testing.T) {
	err := RequireTargetHost()
	onWindows := runtime.GOOS == "windows"
	if onWindows && err != nil {
		t.Fatalf("expected nil on windows build, got %v", err)
	}
	if !onWindows && !IsUnsupported(err) {
		t.Fatalf("expected ErrUnsupported on %s, got %v", runtime.GOOS, err)
	}
}
