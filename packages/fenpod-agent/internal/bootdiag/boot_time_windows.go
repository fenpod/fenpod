//go:build windows

package bootdiag

import "time"

func osBootTime() time.Time {
	boot, err := lastBootTime()
	if err != nil {
		return time.Time{}
	}
	return boot.UTC()
}
