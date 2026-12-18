package agent

import (
	"fmt"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod-core/protocol"
)

// CheckGuestProtocols fetches /v1/info and verifies agent semver + protocol set
// against fenpod-core/protocol.Current and MinAgentVersion.
func (c Client) CheckGuestProtocols(timeout time.Duration) error {
	info := c.Info(timeout)
	if info == nil {
		return fmt.Errorf("guest protocol check: /v1/info unavailable")
	}
	return protocol.Check(info.Version, info.Protocols)
}
