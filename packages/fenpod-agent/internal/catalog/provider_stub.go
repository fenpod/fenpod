//go:build !windows

package catalog

import (
	"context"
	"fmt"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/ospolicy"
)

func runProviderStepPlatform(_ context.Context, provider string, _ InstallSpec, _ string, _ ProviderContext) (StepResult, error) {
	return StepResult{}, fmt.Errorf("catalog provider %q: %w", provider, ospolicy.ErrUnsupported)
}
