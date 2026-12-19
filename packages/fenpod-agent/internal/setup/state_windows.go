//go:build windows

package setup

import (
	"sync"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/reboot"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

var (
	serviceRunMu     sync.Mutex
	serviceRunName   string
	serviceRunCached bool
	serviceRunAt     time.Time
)

const serviceRunCacheTTL = 5 * time.Second

func serviceRunning(name string) bool {
	serviceRunMu.Lock()
	if name == serviceRunName && time.Since(serviceRunAt) < serviceRunCacheTTL {
		v := serviceRunCached
		serviceRunMu.Unlock()
		return v
	}
	serviceRunMu.Unlock()

	v := queryServiceRunning(name)

	serviceRunMu.Lock()
	serviceRunName, serviceRunCached, serviceRunAt = name, v, time.Now()
	serviceRunMu.Unlock()
	return v
}

func queryServiceRunning(name string) bool {
	m, err := mgr.Connect()
	if err != nil {
		return false
	}
	defer m.Disconnect()
	s, err := m.OpenService(name)
	if err != nil {
		return false
	}
	defer s.Close()
	status, err := s.Query()
	if err != nil {
		return false
	}
	state := status.State
	return state == svc.Running || state == svc.StartPending
}

func ScheduleReboot(delaySec int) error {
	return reboot.Schedule(delaySec)
}

// ScheduleShutdown turns Windows off (full shutdown) after delaySec.
func ScheduleShutdown(delaySec int) error {
	return reboot.Shutdown(delaySec)
}
