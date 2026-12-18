//go:build !windows

package setup

import "github.com/fenpod/fenpod/packages/fenpod-agent/internal/ospolicy"

func serviceRunning(_ string) bool { return false }

func ScheduleReboot(_ int) error { return ospolicy.ErrUnsupported }

func ScheduleShutdown(_ int) error { return ospolicy.ErrUnsupported }
