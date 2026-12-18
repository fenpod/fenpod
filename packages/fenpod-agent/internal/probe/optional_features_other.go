//go:build !windows

package probe

import (
	"context"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/ospolicy"
)

type OptionalFeaturesOptions struct {
	StampPath        string
	StampValue       string
	RebootMarkerPath string
	StartServices    []string
	WaitModule       string
	WaitModuleSec    int
	RebootDelaySec   int
}

type OptionalFeaturesOutcome struct {
	Enabled      []string `json:"enabled"`
	NeedReboot   bool     `json:"need_reboot"`
	Ready        bool     `json:"ready"`
	StampWritten bool     `json:"stamp_written"`
	Skipped      bool     `json:"skipped,omitempty"`
	Detail       string   `json:"detail,omitempty"`
}

func RunOptionalFeaturesApply(_ context.Context, _ []string, _ OptionalFeaturesOptions) (OptionalFeaturesOutcome, int, error) {
	return OptionalFeaturesOutcome{}, 1, ospolicy.ErrUnsupported
}
