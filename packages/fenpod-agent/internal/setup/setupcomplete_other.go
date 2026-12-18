//go:build !windows

package setup

import "github.com/fenpod/fenpod/packages/fenpod-agent/internal/ospolicy"

func RunSetupComplete(_ SetupCompleteOptions) error {
	return ospolicy.ErrUnsupported
}
