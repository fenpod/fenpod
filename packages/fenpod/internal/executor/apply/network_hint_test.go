package apply

import (
	"strings"
	"testing"

	corecatalog "github.com/fenpod/fenpod/packages/fenpod-core/catalog"

	"github.com/fenpod/fenpod/packages/fenpod/internal/project"
)

func TestNetworkFailureHint(t *testing.T) {
	proj := &project.Project{WorkspaceRoot: "/work/my project"}
	got := networkFailureHint("winget exit 1 for Git.Git: Windows "+corecatalog.NetworkFailureText, proj, "/home/me/.fenpod/qemu/dev-vm")
	if !strings.Contains(got, `fenpod project up --project "/work/my project" --vm-name "dev-vm" --apply-guest`) {
		t.Fatalf("hint %q", got)
	}
	if got := networkFailureHint("winget has no package with the id Nope", proj, "/vm"); got != "" {
		t.Fatalf("hint for another failure: %q", got)
	}
}
