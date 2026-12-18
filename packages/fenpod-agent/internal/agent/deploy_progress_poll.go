package agent

import (
	"time"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/observability"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/progress"
)

// Must stay aligned with packages/fenpod/internal/deployprogress.GuestPollInterval.
const deployProgressPollInterval = 2 * time.Second

// After the host stops serving progress:
//   - terminal snapshots (ok/error) clear quickly — deploy already finished
//   - in-progress snapshots wait longer — brief artifact HTTP blips must not
//     wipe a live VS/MSBuild overlay
const (
	deployProgressStaleTerminal   = 4 * time.Second
	deployProgressStaleInProgress = 45 * time.Second
)

// StartDeployProgressPoller polls host-to-guest DeployProgress every 2s and
// merges it into the activity tracker for UI and tray.
func (s *Server) StartDeployProgressPoller() {
	if s == nil {
		return
	}
	s.deployPollOnce.Do(func() {
		go s.pollDeployProgressLoop()
	})
}

func (s *Server) pollDeployProgressLoop() {
	ticker := time.NewTicker(deployProgressPollInterval)
	defer ticker.Stop()
	s.pollDeployProgressOnce()
	for range ticker.C {
		s.pollDeployProgressOnce()
	}
}

func (s *Server) pollDeployProgressOnce() {
	if s.cfg.ArtifactHTTPBase == "" {
		return
	}
	rep := progress.NewReporter(s.progress, nil)
	dp, err := rep.ReadDeployProgress()
	tr := s.obs
	if tr == nil {
		tr = observability.Default()
	}
	if err != nil {
		s.handleDeployPollError(err, tr)
		return
	}
	s.mu.Lock()
	s.lastDeployPollErr = ""
	s.deployPollFailSince = time.Time{}
	s.mu.Unlock()
	if dp == nil {
		return
	}

	s.mu.Lock()
	s.deployPollEverSeen = true
	s.deployPollLastTerminal = dp.Terminal()
	s.mu.Unlock()

	view := observability.DeployProgressView{
		OverallPct:     dp.OverallPct,
		TaskPct:        dp.TaskPct,
		Phase:          dp.Phase,
		PhaseIndex:     dp.PhaseIndex,
		PhaseCount:     dp.PhaseCount,
		TaskLabel:      firstNonEmptyStr(dp.TaskLabel, dp.TaskID),
		Message:        dp.Message,
		Operation:      dp.Operation,
		TaskStatus:     dp.TaskStatus,
		ElapsedSeconds: dp.ElapsedSeconds,
		ETASeconds:     dp.ETASeconds,
	}
	// Terminal frames never carry a meaningful ETA; drop any stale value.
	if dp.Terminal() {
		view.ETASeconds = 0
	}
	tr.SetDeployProgress(view, -1)
}

func (s *Server) handleDeployPollError(err error, tr *observability.Tracker) {
	s.mu.Lock()
	same := s.lastDeployPollErr == err.Error()
	if !same {
		s.lastDeployPollErr = err.Error()
		if s.log != nil {
			s.log.Warn("deploy progress poll", "err", err.Error())
		}
	}
	if s.deployPollFailSince.IsZero() {
		s.deployPollFailSince = time.Now()
	}
	clear := deployProgressShouldClear(
		s.deployPollFailSince,
		time.Now(),
		s.deployPollEverSeen,
		s.deployPollLastTerminal,
	)
	s.mu.Unlock()
	if clear {
		tr.ClearDeployProgress()
	}
}

// deployProgressShouldClear decides when a cached host overlay must be dropped
// because artifact HTTP is gone. Never clears if no snapshot was ever seen.
func deployProgressShouldClear(failSince, now time.Time, everSeen, lastTerminal bool) bool {
	if !everSeen || failSince.IsZero() {
		return false
	}
	grace := deployProgressStaleInProgress
	if lastTerminal {
		grace = deployProgressStaleTerminal
	}
	return !now.Before(failSince.Add(grace))
}

func firstNonEmptyStr(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}
