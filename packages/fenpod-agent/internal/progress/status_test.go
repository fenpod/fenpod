package progress_test

import (
	"testing"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/progress"
)

func TestStatusFromProvider(t *testing.T) {
	tests := []struct {
		in   string
		want progress.Status
	}{
		{"ok", progress.StatusOK},
		{"error", progress.StatusError},
		{"skipped", progress.StatusSkipped},
		{"running", progress.StatusRunning},
		{"", progress.StatusRunning},
		{"unknown", progress.StatusRunning},
	}
	for _, tc := range tests {
		if got := progress.StatusFromProvider(tc.in); got != tc.want {
			t.Fatalf("StatusFromProvider(%q)=%q want %q", tc.in, got, tc.want)
		}
	}
}
