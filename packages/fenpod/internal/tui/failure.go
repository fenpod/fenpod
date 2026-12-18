package tui

import (
	"strings"

	"github.com/fenpod/fenpod/packages/fenpod/internal/observability"
)

// RenderFailure is the G4.3 failure panel (G14 nested errors + log paths + /ui/).
func RenderFailure(r observability.FailureReport) string {
	return strings.Join(observability.FormatOperationFailure(r), "\n")
}
