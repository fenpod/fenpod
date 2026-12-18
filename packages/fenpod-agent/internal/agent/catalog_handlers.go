package agent

import (
	"net/http"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/catalog"
)

func (s *Server) handleCatalog(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, catalog.BuildViewSnapshot(s.cfg.Workdir))
}
