package ospolicy

import (
	"errors"
	"fmt"
	"runtime"
)

// TargetGuestOS is the guest operating system this agent manages.
const TargetGuestOS = "windows"

// ErrUnsupported is returned when an operation requires the target guest OS.
var ErrUnsupported = fmt.Errorf("fenpod-agent: requires %s guest", TargetGuestOS)

// IsTargetHost reports whether the current build target can run guest operations.
func IsTargetHost() bool {
	return runtime.GOOS == TargetGuestOS
}

// RequireTargetHost returns ErrUnsupported when not building for the guest OS.
func RequireTargetHost() error {
	if IsTargetHost() {
		return nil
	}
	return ErrUnsupported
}

// IsUnsupported reports whether err is ErrUnsupported (including wrapped).
func IsUnsupported(err error) bool {
	return errors.Is(err, ErrUnsupported)
}
