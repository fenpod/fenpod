package agent

import (
	"net/http"
	"strings"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/jobs"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/observability"
)

type activityResponse struct {
	Activity    observability.ActivityState `json:"activity"`
	RunningJobs []runningJobView            `json:"runningJobs"`
	RecentHTTP  []observability.HTTPCall    `json:"recentHttp"`
}

type runningJobView struct {
	ID        string `json:"id"`
	Status    string `json:"status"`
	Command   string `json:"command"`
	TaskType  string `json:"taskType,omitempty"`
	StartedAt string `json:"startedAt"`
	Error     string `json:"error,omitempty"`
}

func (s *Server) handleActivity(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.activitySnapshot())
}

func (s *Server) activitySnapshot() activityResponse {
	tr := s.obs
	if tr == nil {
		tr = observability.Default()
	}
	return activityResponse{
		Activity:    tr.Current(),
		RunningJobs: listRunningJobs(s.jobs),
		RecentHTTP:  tr.RecentHTTP(40),
	}
}

func listRunningJobs(jm *jobs.Manager) []runningJobView {
	if jm == nil {
		return nil
	}
	rows := make([]runningJobView, 0)
	for _, j := range jm.List() {
		if j.Status != jobs.StatusRunning && j.Status != jobs.StatusQueued {
			continue
		}
		rows = append(rows, runningJobView{
			ID: j.ID, Status: string(j.Status), Command: strings.Join(j.Command, " "),
			TaskType: j.TaskType, StartedAt: j.StartedAt.Format("2006-01-02T15:04:05Z07:00"), Error: j.Error,
		})
	}
	return rows
}
