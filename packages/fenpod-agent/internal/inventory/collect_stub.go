//go:build !windows

package inventory

import "github.com/fenpod/fenpod/packages/fenpod-agent/internal/ospolicy"

func collectPlatform(opts Options) (map[string]any, error) {
	_ = opts
	return nil, ospolicy.ErrUnsupported
}
