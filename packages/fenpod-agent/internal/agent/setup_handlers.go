package agent

import (
	"encoding/json"
	"io"
	"net/http"
	"runtime"
	"strings"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/bootdiag"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/deploymeta"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/observability"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/setup"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/version"
	"github.com/fenpod/fenpod/packages/fenpod-core/protocol"
)

// enrichQuiescence attaches the installer command and the latest vendor-log line
// so host quiet-waits see both Windows servicing detail and what the install is doing.
func enrichQuiescence(q setup.Quiescence) setup.Quiescence {
	cur := observability.Default().Current()
	waiting := strings.TrimSpace(cur.WaitingOn)
	if waiting == "" && strings.TrimSpace(cur.Summary) != "" && cur.Active {
		waiting = strings.TrimSpace(cur.Summary)
	}
	var lines []string
	if waiting != "" {
		lines = append(lines, "agent: "+waiting)
	}
	if tail := strings.TrimSpace(cur.LogTail); tail != "" {
		lines = append(lines, "installer: "+tail)
	}
	if len(lines) == 0 {
		return q
	}
	fresh := make([]string, 0, len(lines))
	for _, line := range lines {
		seen := false
		for _, d := range q.Detail {
			if d == line {
				seen = true
				break
			}
		}
		if !seen {
			fresh = append(fresh, line)
		}
	}
	q.Detail = append(fresh, q.Detail...)
	return q
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":    "ok",
		"agent":     version.Name,
		"version":   version.Version,
		"protocols": protocol.Current().Map(),
	})
}

func (s *Server) setupStatus() setup.Status {
	return setup.Inspect(setup.Options{
		Workdir:     s.cfg.Workdir,
		Profile:     s.cfg.Profile,
		ServiceName: s.cfg.ServiceName,
	})
}

// setupStatusReady re-reconciles the reboot marker then inspects. Used by /v1/ready
// only — /local/status and /v1/info must stay cheap for the tray (2s poll, 4s timeout).
func (s *Server) setupStatusReady() setup.Status {
	if _, err := setup.ReconcileRebootMarkerSafe(s.cfg.Workdir, bootdiag.OSBootTime()); err != nil {
		s.log.Debug("reboot marker reconcile", "err", err.Error())
	}
	return s.setupStatus()
}

func (s *Server) handleInfo(w http.ResponseWriter, r *http.Request) {
	st := s.setupStatus()
	deploy, _ := deploymeta.Load(s.cfg.Workdir)
	boot := bootdiag.QuickSnapshot()
	writeJSON(w, http.StatusOK, map[string]any{
		"name":               version.Name,
		"version":            version.Version,
		"buildTime":          version.BuildTime,
		"gitCommit":          version.GitCommit,
		"buildSummary":       version.BuildSummary(),
		"protocols":          protocol.Current().Map(),
		"profile":            s.cfg.Profile,
		"setupPhase":         st.SetupPhase,
		"installHandoffHint": st.InstallHandoffHint,
		"handoffSafe":        st.HandoffSafe,
		"ready":              st.Ready,
		"os":                 runtime.GOOS,
		"arch":               runtime.GOARCH,
		"listen":             s.cfg.Listen,
		"workdir":            s.cfg.Workdir,
		"capabilities": map[string]bool{
			"exec":           s.effectiveRawExecEnabled(),
			"files":          true,
			"tasks":          true,
			"progress":       true,
			"logs":           true,
			"reboot":         true,
			"shutdown":       runtime.GOOS == "windows",
			"serviceControl": runtime.GOOS == "windows",
		},
		"setup": map[string]any{
			"serviceRunning":   st.ServiceRunning,
			"readyJsonPresent": st.ReadyJSONPresent,
			"setupCompleteOk":  st.SetupCompleteOK,
			"rebootPending":    st.RebootPending,
			"reasons":          st.Reasons,
		},
		"quiescence":       enrichQuiescence(setup.InspectQuiescence()),
		"progressUrl":      s.cfg.ProgressURL,
		"artifactHttpBase": s.cfg.ArtifactHTTPBase,
		"uptimeSeconds":    int(time.Since(s.startedAt).Seconds()),
		"processStartedAt": s.startedAt.UTC().Format(time.RFC3339Nano),
		"osLastBootAt":     boot.OSLastBootAt,
		"osUptimeSeconds":  boot.OSUptimeSeconds,
		"wuDeferred":       boot.WUDeferred,
		"wuStampPath":      boot.WUStampPath,
		"auOptions":        boot.AUOptions,
		"pendingReboot":    st.RebootPending,
		"activity":         s.activitySnapshot(),
		"deploy":           deploy,
	})
}

func (s *Server) handleReady(w http.ResponseWriter, r *http.Request) {
	st := s.setupStatusReady()
	if st.RebootPending || !st.Ready {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{
			"ready":              false,
			"profile":            s.cfg.Profile,
			"setupPhase":         st.SetupPhase,
			"installHandoffHint": st.InstallHandoffHint,
			"reasons":            st.Reasons,
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ready":              true,
		"profile":            s.cfg.Profile,
		"setupPhase":         st.SetupPhase,
		"installHandoffHint": st.InstallHandoffHint,
		"handoffSafe":        st.HandoffSafe,
	})
}

func (s *Server) handleReboot(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Reason       string `json:"reason"`
		DelaySeconds int    `json:"delaySeconds"`
	}
	if r.Body != nil {
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
			return
		}
	}
	if req.DelaySeconds <= 0 {
		req.DelaySeconds = 5
	}
	if err := setup.MarkRebootPending(s.cfg.Workdir, req.Reason, req.DelaySeconds); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.log.Info("reboot scheduled", "reason", req.Reason, "delay_seconds", req.DelaySeconds)
	go func() {
		time.Sleep(time.Duration(req.DelaySeconds) * time.Second)
		if err := setup.ScheduleReboot(0); err != nil {
			s.log.Error("reboot failed", "err", err.Error())
		}
	}()
	writeJSON(w, http.StatusAccepted, map[string]any{
		"ok":           true,
		"delaySeconds": req.DelaySeconds,
		"reason":       req.Reason,
	})
}

// handleShutdown turns Windows off cleanly at the host's request (stop-vm, saving a
// disk). The pending marker keeps /v1/ready false until the next boot, like a reboot.
func (s *Server) handleShutdown(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Reason       string `json:"reason"`
		DelaySeconds int    `json:"delaySeconds"`
	}
	if r.Body != nil {
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil && err != io.EOF {
			writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
			return
		}
	}
	if req.DelaySeconds <= 0 {
		req.DelaySeconds = 2
	}
	if strings.TrimSpace(req.Reason) == "" {
		req.Reason = "host-shutdown"
	}
	if err := setup.MarkRebootPending(s.cfg.Workdir, req.Reason, req.DelaySeconds); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.log.Info("shutdown scheduled", "reason", req.Reason, "delay_seconds", req.DelaySeconds)
	go func() {
		time.Sleep(time.Duration(req.DelaySeconds) * time.Second)
		if err := setup.ScheduleShutdown(0); err != nil {
			s.log.Error("shutdown failed", "err", err.Error())
			_ = setup.ClearRebootPending(s.cfg.Workdir)
		}
	}()
	writeJSON(w, http.StatusAccepted, map[string]any{
		"ok":           true,
		"delaySeconds": req.DelaySeconds,
		"reason":       req.Reason,
	})
}
