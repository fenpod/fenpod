//go:build !windows

package reboot

import "github.com/fenpod/fenpod/packages/fenpod-agent/internal/ospolicy"

func Schedule(_ int) error {
	return ospolicy.ErrUnsupported
}

func Shutdown(_ int) error {
	return ospolicy.ErrUnsupported
}
