//go:build !windows

package serviceops

import (
	"context"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/ospolicy"
)

func RunBatchStartPass(_ context.Context, _ BatchStartOptions) (BatchStartOutcome, int, error) {
	return BatchStartOutcome{}, 1, ospolicy.ErrUnsupported
}
