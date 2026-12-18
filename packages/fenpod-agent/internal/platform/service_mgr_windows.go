//go:build windows

package platform

import (
	"fmt"

	"golang.org/x/sys/windows/svc/mgr"
)

func withServiceManager(fn func(*mgr.Mgr) error) error {
	m, err := mgr.Connect()
	if err != nil {
		return fmt.Errorf("connect service manager: %w", err)
	}
	defer m.Disconnect()
	return fn(m)
}
