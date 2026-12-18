//go:build !windows

package serviceops

import (
	"context"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/ospolicy"
)

// StartResilient is only supported on Windows guests.
func StartResilient(_ context.Context, _ ResilientStartOptions) (ResilientStartOutcome, int, error) {
	return ResilientStartOutcome{}, 1, ospolicy.ErrUnsupported
}
