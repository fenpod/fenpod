//go:build !windows

package bootdiag

import "github.com/fenpod/fenpod/packages/fenpod-agent/internal/wupolicy"

func collect() Report {
	return Report{
		WUDeferred:  wupolicy.IsDeferred(),
		WUStampPath: wupolicy.StampPath(),
		Errors:      []string{"bootdiag requires Windows guest"},
	}
}
