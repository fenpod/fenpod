package qemu

import (
	"runtime"
	"testing"
)

func TestMaybeRTCResetReinjectionNoPanic(t *testing.T) {
	// Must be a no-op when QMP is absent (and on non-Linux-amd64 hosts).
	MaybeRTCResetReinjection(t.TempDir())
	MaybeRTCResetReinjection("")
	if runtime.GOOS == "linux" && runtime.GOARCH == "amd64" {
		t.Log("Linux amd64: rtc-reset-reinjection attempted (QMP absent → silent skip)")
	}
}
