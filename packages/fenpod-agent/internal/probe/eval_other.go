//go:build !windows

package probe

import (
	"context"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/checkreport"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/ospolicy"
)

func evalCheck(spec CheckSpec, _ Env) checkreport.Check {
	_ = spec
	return checkreport.Check{Name: spec.Name, OK: false, Detail: ospolicy.ErrUnsupported.Error()}
}

func ApplyOptionalFeatures(_ context.Context, _ []string) ([]string, bool, error) {
	return nil, false, ospolicy.ErrUnsupported
}
