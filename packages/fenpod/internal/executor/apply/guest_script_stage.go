package apply

import (
	"fmt"
	"os"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod/internal/agent"
	"github.com/fenpod/fenpod/packages/fenpod/internal/executor/guest"
	"github.com/fenpod/fenpod/packages/fenpod/internal/project"
)

// stageGuestScriptCopies pushes install.copies to the guest (shared by guest_script
// and guest_url_catalog). Error strings keep the historical "copy failed: …" prefix.
func stageGuestScriptCopies(
	client *agent.Client,
	proj *project.Project,
	harnessRoot string,
	install map[string]any,
) error {
	copies, err := guest.ParseGuestScriptCopies(proj, install, harnessRoot)
	if err != nil {
		return err
	}
	for _, pair := range copies {
		body, err := os.ReadFile(pair[0])
		if err != nil {
			return fmt.Errorf("copy failed: %s", err.Error())
		}
		dest := guest.GuestDeliverPath(pair[1])
		if err := client.WriteFileRetry(dest, body, 60*time.Second, 0); err != nil {
			return fmt.Errorf("copy failed: %s", err.Error())
		}
	}
	return nil
}
