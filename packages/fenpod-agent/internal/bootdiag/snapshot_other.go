//go:build !windows

package bootdiag

import "github.com/fenpod/fenpod/packages/fenpod-agent/internal/wupolicy"

func quickSnapshot() Snapshot {
	return Snapshot{
		WUDeferred:  wupolicy.IsDeferred(),
		WUStampPath: wupolicy.StampPath(),
	}
}
