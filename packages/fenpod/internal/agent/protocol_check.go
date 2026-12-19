package agent

import (
	"fmt"
	"os"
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

// protocolCheckPause is the wait between two tries of WaitGuestProtocols.
var protocolCheckPause = 2 * time.Second

// WaitGuestProtocols is CheckGuestProtocols for an agent that may be restarting:
// on a new Windows the agent is installed as a service moments after it first
// answers, and an agent upgrade restarts it too. An agent that does not answer
// is asked again until patience runs out; an agent that answers with a version
// or protocol this host cannot work with is an error at once.
func (c Client) WaitGuestProtocols(perTry, patience time.Duration) error {
	deadline := time.Now().Add(patience)
	told := false
	for {
		if info := c.Info(perTry); info != nil {
			return protocol.Check(info.Version, info.Protocols)
		}
		if !time.Now().Before(deadline) {
			return fmt.Errorf("guest protocol check: the agent in the VM did not answer /v1/info for %s", patience.Round(time.Second))
		}
		if !told {
			told = true
			fmt.Fprintf(os.Stderr, "The agent in the VM is not answering (it may be restarting); waiting up to %s…\n", patience.Round(time.Second))
		}
		time.Sleep(protocolCheckPause)
	}
}
