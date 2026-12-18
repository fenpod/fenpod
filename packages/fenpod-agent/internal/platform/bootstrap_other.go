//go:build !windows

package platform

import "github.com/fenpod/fenpod/packages/fenpod-agent/internal/ospolicy"

func Bootstrap(_ BootstrapOptions) error {
	return ospolicy.ErrUnsupported
}

func Stage(_, _ string) error {
	return ospolicy.ErrUnsupported
}
