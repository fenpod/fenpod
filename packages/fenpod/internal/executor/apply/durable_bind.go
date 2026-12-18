package apply

import (
	"strings"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod/internal/agent"
	"github.com/fenpod/fenpod/packages/fenpod/internal/project"
	"github.com/fenpod/fenpod/packages/fenpod/internal/qemu"
	"github.com/fenpod/fenpod/packages/fenpod/internal/scratch"
)

// syncDurableGuestIdentity binds host durable-ok to the live VM reincarnation
// (guest-gen file + optional agent deploy.deployed_at).
func syncDurableGuestIdentity(proj *project.Project, vmDir string, client *agent.Client) {
	if proj == nil {
		return
	}
	gen := ""
	if strings.TrimSpace(vmDir) != "" {
		if g, err := qemu.EnsureGuestGen(vmDir); err == nil {
			gen = g
		}
	}
	deployedAt := ""
	if client != nil {
		if info := client.Info(5 * time.Second); info != nil {
			deployedAt = deployDeployedAtFromInfo(info.Raw)
		}
	}
	scratch.SyncDurableGuestIdentity(proj, gen, deployedAt)
}

func deployDeployedAtFromInfo(raw map[string]any) string {
	if raw == nil {
		return ""
	}
	dep, _ := raw["deploy"].(map[string]any)
	if dep == nil {
		return ""
	}
	for _, k := range []string{"deployed_at", "deployedAt"} {
		if s, ok := dep[k].(string); ok {
			if s = strings.TrimSpace(s); s != "" {
				return s
			}
		}
	}
	return ""
}
