package apply

import (
	"time"

	"github.com/fenpod/fenpod/packages/fenpod/internal/agent"
)

// verifyGuestProtocols checks agent semver + protocol registry.
// Overridable in unit tests that mock the agent without a full /v1/info surface.
var verifyGuestProtocols = defaultVerifyGuestProtocols

func defaultVerifyGuestProtocols(c *agent.Client) error {
	if c == nil {
		return nil
	}
	// One unanswered request is not a broken agent: see WaitGuestProtocols.
	return c.WaitGuestProtocols(5*time.Second, 90*time.Second)
}
