package agent

import (
	"net"
	"net/http"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/setup"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/version"
)

// LocalStatus is the read-only summary served to processes on the same machine
// (the tray app). It carries no secrets and accepts no input.
type LocalStatus struct {
	Name          string           `json:"name"`
	Version       string           `json:"version"`
	Build         string           `json:"build"`
	Profile       string           `json:"profile"`
	SetupPhase    string           `json:"setupPhase"`
	Hint          string           `json:"hint"`
	Ready         bool             `json:"ready"`
	RebootPending bool             `json:"rebootPending"`
	Quiescence    setup.Quiescence `json:"quiescence"`
	Activity      activityResponse `json:"activity"`
	HostBase      string           `json:"hostBase,omitempty"`
	UptimeSeconds int              `json:"uptimeSeconds"`
}

func (s *Server) localStatus() LocalStatus {
	st := s.setupStatus()
	act := s.activitySnapshot()
	act.RecentHTTP = nil // not useful to a status display
	// Served without a token: keep job command lines and error text out of it.
	jobs := make([]runningJobView, len(act.RunningJobs))
	for i, j := range act.RunningJobs {
		jobs[i] = runningJobView{ID: j.ID, Status: j.Status, TaskType: j.TaskType, StartedAt: j.StartedAt}
	}
	act.RunningJobs = jobs
	return LocalStatus{
		Name:          version.Name,
		Version:       version.Version,
		Build:         version.BuildSummary(),
		Profile:       s.cfg.Profile,
		SetupPhase:    st.SetupPhase,
		Hint:          st.InstallHandoffHint,
		Ready:         st.Ready,
		RebootPending: st.RebootPending,
		Quiescence:    enrichQuiescence(setup.InspectQuiescence()),
		Activity:      act,
		HostBase:      s.cfg.ArtifactHTTPBase,
		UptimeSeconds: int(time.Since(s.startedAt).Seconds()),
	}
}

// handleLocalStatus serves /local/status without a token, to loopback clients only.
// Requests forwarded from the host arrive from the NAT gateway address and are refused.
func (s *Server) handleLocalStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if !isLoopbackRemote(r.RemoteAddr) {
		writeError(w, http.StatusForbidden, "local clients only")
		return
	}
	writeJSON(w, http.StatusOK, s.localStatus())
}

func isLoopbackRemote(remoteAddr string) bool {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		host = remoteAddr
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
