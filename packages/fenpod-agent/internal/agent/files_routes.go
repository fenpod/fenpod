package agent

import "net/http"

func (s *Server) handleFiles(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodPut:
		HandlePutFile(s.cfg.Workdir, w, r)
	case http.MethodGet:
		HandleGetFile(s.cfg.Workdir, w, r)
	case http.MethodDelete:
		HandleDeleteFile(s.cfg.Workdir, w, r)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}
