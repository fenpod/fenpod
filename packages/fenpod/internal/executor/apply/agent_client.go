package apply

import (
	"strings"

	"github.com/fenpod/fenpod/packages/fenpod/internal/agent"
)

// resolveApplyAgentClient returns an agent client for apply flows and runs the
// protocol gate. On failure, fail is a ready-to-return ApplyResult (callers may
// set PlanPath or other fields).
func resolveApplyAgentClient(existing *agent.Client, vmDir string) (client *agent.Client, fail *ApplyResult) {
	client = existing
	if client == nil {
		if strings.TrimSpace(vmDir) == "" {
			return nil, &ApplyResult{
				OK: false, Status: "agent_error",
				Message: "vm dir or agent client required",
				Errors:  []string{"pass --vm-dir"},
			}
		}
		c, err := agent.ClientForVMDir(vmDir)
		if err != nil {
			return nil, &ApplyResult{
				OK: false, Status: "agent_error",
				Message: err.Error(), Errors: []string{err.Error()},
			}
		}
		client = &c
	}
	if err := verifyGuestProtocols(client); err != nil {
		return nil, &ApplyResult{
			OK: false, Status: "protocol_error",
			Message: err.Error(), Errors: []string{err.Error()},
		}
	}
	return client, nil
}
