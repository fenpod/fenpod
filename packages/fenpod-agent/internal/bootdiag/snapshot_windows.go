//go:build windows

package bootdiag

import (
	"time"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/wupolicy"
)

func quickSnapshot() Snapshot {
	s := Snapshot{
		WUDeferred:  wupolicy.IsDeferred(),
		WUStampPath: wupolicy.StampPath(),
	}
	if v, ok := readAUOptions(); ok {
		s.AUOptions = &v
	}
	if boot, err := lastBootTime(); err == nil {
		s.OSLastBootAt = boot.UTC().Format(time.RFC3339Nano)
		s.OSUptimeSeconds = uptimeFromBoot(boot)
	}
	return s
}
