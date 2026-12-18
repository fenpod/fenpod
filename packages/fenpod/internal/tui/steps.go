package tui

import (
	"fmt"
	"strings"

	"github.com/fenpod/fenpod/packages/fenpod/internal/automate"
	"github.com/fenpod/fenpod/packages/fenpod/internal/env"
)

func UseColor() bool {
	return !env.PlainOutput()
}

func statusGlyph(st automate.StepStatus) string {
	switch st {
	case automate.StepOK:
		return "ok"
	case automate.StepSkipped:
		return "skip"
	case automate.StepFailed:
		return "FAIL"
	case automate.StepRunning:
		return "run"
	default:
		return "...."
	}
}

// RenderSteps is the automate step dashboard (plain ASCII; JSON remains CI primary).
func RenderSteps(title string, steps []automate.Step) string {
	var b strings.Builder
	if title != "" {
		b.WriteString(title)
		b.WriteByte('\n')
	}
	for _, s := range steps {
		msg := s.Message
		if msg == "" {
			msg = s.Label
		}
		fmt.Fprintf(&b, "  [%s] %-14s %s\n", statusGlyph(s.Status), s.ID, msg)
	}
	return strings.TrimRight(b.String(), "\n")
}
