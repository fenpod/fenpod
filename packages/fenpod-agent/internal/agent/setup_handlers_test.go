package agent

import (
	"strings"
	"testing"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/observability"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/setup"
)

func TestEnrichQuiescenceIncludesInstallerLog(t *testing.T) {
	prev := observability.Default()
	tr := observability.NewTracker(4)
	observability.SetDefault(tr)
	t.Cleanup(func() { observability.SetDefault(prev) })

	end := tr.Begin("task", "fenpod.toolchain-install visual-studio", "visual-studio")
	defer end()
	tr.SetWaitingOn("vs_setup.exe --passive --wait")
	tr.SetLogTail("Installing Microsoft.VisualStudio.Workload.ManagedDesktop")

	q := enrichQuiescence(setup.Quiescence{Detail: []string{"windows servicing"}})
	joined := strings.Join(q.Detail, "\n")
	if !strings.Contains(joined, "agent: vs_setup.exe --passive --wait") {
		t.Fatalf("missing command:\n%s", joined)
	}
	if !strings.Contains(joined, "installer: Installing Microsoft.VisualStudio.Workload.ManagedDesktop") {
		t.Fatalf("missing log tail:\n%s", joined)
	}
	if !strings.HasSuffix(joined, "windows servicing") {
		t.Fatalf("existing detail was dropped:\n%s", joined)
	}

	again := enrichQuiescence(q)
	if len(again.Detail) != len(q.Detail) {
		t.Fatalf("duplicated lines: %v", again.Detail)
	}
}
