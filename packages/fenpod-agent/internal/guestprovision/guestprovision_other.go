//go:build !windows

package guestprovision

import "github.com/fenpod/fenpod/packages/fenpod-agent/internal/ospolicy"

func InstallVirtioGuest(_, _ string) error             { return ospolicy.ErrUnsupported }
func SetQemuGuestAgentDefaults(_ string, _ bool) error { return ospolicy.ErrUnsupported }
func EnableRDP(_ string) error                         { return ospolicy.ErrUnsupported }
