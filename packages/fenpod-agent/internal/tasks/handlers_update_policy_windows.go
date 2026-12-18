//go:build windows

package tasks

import "github.com/fenpod/fenpod/packages/fenpod-agent/internal/wupolicy"

func applyUpdatePolicy(mode string, pauseDays int) (map[string]any, error) {
	if mode == "resume" {
		return wupolicy.Resume()
	}
	return wupolicy.Defer(pauseDays)
}
