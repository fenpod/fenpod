package agent

import (
	"fmt"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod/internal/env"
)

// ClientForVMDir builds an agent HTTP client from per-VM token + NAT host port.
func ClientForVMDir(vmDir string) (Client, error) {
	token := ResolveTokenForVM(vmDir)
	if token == "" {
		return Client{}, fmt.Errorf("agent token missing (set FENPOD_AGENT_TOKEN or %s/.fenpod/agent-token.txt)", vmDir)
	}
	host, port := AgentNATHostPort(vmDir)
	return Client{
		BaseURL: env.AgentBaseURL(host, port),
		Token:   token,
		Timeout: 300 * time.Second,
	}, nil
}
