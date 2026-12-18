//go:build !windows

package wupolicy

import "github.com/fenpod/fenpod/packages/fenpod-agent/internal/ospolicy"

func stampPresent() bool { return false }

// Defer is unsupported off Windows.
func Defer(_ int) (map[string]any, error) {
	return nil, ospolicy.ErrUnsupported
}

// Resume is unsupported off Windows.
func Resume() (map[string]any, error) {
	return nil, ospolicy.ErrUnsupported
}
