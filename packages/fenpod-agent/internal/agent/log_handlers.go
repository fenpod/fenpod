package agent

import (
	"net/http"
	"strings"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/logs"
)

func (s *Server) handleListLogs(w http.ResponseWriter, r *http.Request) {
	entries := logs.List(s.cfg.Workdir)
	writeJSON(w, http.StatusOK, map[string]any{"logs": entries})
}

func (s *Server) handleGetLog(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/v1/logs/")
	id = strings.Trim(id, "/")
	if id == "" {
		writeError(w, http.StatusBadRequest, "log id required")
		return
	}
	path, err := logs.Resolve(s.cfg.Workdir, id)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	text, err := logs.Tail(path, 128*1024)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte(text))
}
