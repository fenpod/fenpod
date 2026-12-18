package qemu

import (
	"runtime"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod/internal/qemu/qmp"
)

// MaybeRTCResetReinjection reinjects pending RTC interrupts after host suspend/resume.
// Only meaningful on Linux amd64 (q35+KVM); no-op on Darwin ARM / Linux arm64.
func MaybeRTCResetReinjection(vmDir string) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		return
	}
	if vmDir == "" {
		return
	}
	res := qmp.Execute(CommandSocketPath(vmDir), "rtc-reset-reinjection", nil, 5*time.Second)
	if res.OK {
		WriteInstallBootLog(vmDir, "qmp: rtc-reset-reinjection ok")
	}
}
