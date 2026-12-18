package apply

import (
	"time"

	"github.com/fenpod/fenpod/packages/fenpod/internal/agent"
	"github.com/fenpod/fenpod/packages/fenpod/internal/env"
)

// postSetupCompleteQuietDrainOpts wires the shared PostSetupComplete quiet-wait
// env knobs. Call sites keep distinct OnTick (servicing stderr vs deployprogress)
// and timeout caps (servicing clamps to 15m).
func postSetupCompleteQuietDrainOpts(
	timeout time.Duration,
	onTick func(elapsed time.Duration, activeBusy []string, guestDetail []string),
) agent.WaitQuietForRebootOptions {
	return agent.WaitQuietForRebootOptions{
		Timeout:             timeout,
		MinQuiet:            env.PostSetupCompleteMinQuiet(),
		AfterServicingQuiet: env.PostSetupCompleteServicingQuiet(),
		ServicingTimeout:    env.PostSetupCompleteServicingTimeout(),
		OnTick:              onTick,
	}
}
