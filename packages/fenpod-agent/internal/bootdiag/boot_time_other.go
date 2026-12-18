//go:build !windows

package bootdiag

import "time"

func osBootTime() time.Time { return time.Time{} }
