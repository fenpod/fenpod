package agent

import "net/http"

type v1Handler func(*Server, http.ResponseWriter, *http.Request)

type v1Route struct {
	method  string
	match   func(*http.Request) bool
	handler v1Handler
}

func (s *Server) handleV1(w http.ResponseWriter, r *http.Request) {
	for _, route := range s.v1Routes() {
		if !route.match(r) {
			continue
		}
		if route.method != "" && r.Method != route.method {
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		route.handler(s, w, r)
		return
	}
	writeError(w, http.StatusNotFound, "not found")
}

// v1Routes order matters: job stdout/stderr/cancel before generic /v1/jobs/ GET.
func (s *Server) v1Routes() []v1Route {
	return []v1Route{
		{method: http.MethodGet, match: pathIs("/v1/logs"), handler: (*Server).handleListLogs},
		{method: http.MethodGet, match: pathPrefix("/v1/logs/"), handler: (*Server).handleGetLog},
		{method: http.MethodGet, match: pathIs("/v1/activity"), handler: (*Server).handleActivity},
		{method: http.MethodGet, match: pathIs("/v1/catalog"), handler: (*Server).handleCatalog},
		{method: http.MethodGet, match: pathIs("/v1/info"), handler: (*Server).handleInfo},
		{method: http.MethodGet, match: pathIs("/v1/ready"), handler: (*Server).handleReady},
		{method: http.MethodPost, match: pathIs("/v1/reboot"), handler: (*Server).handleReboot},
		{method: http.MethodPost, match: pathIs("/v1/shutdown"), handler: (*Server).handleShutdown},
		{method: http.MethodPost, match: pathIs("/v1/jobs"), handler: (*Server).handleCreateJob},
		{method: http.MethodGet, match: jobSubpath("/stdout"), handler: (*Server).handleJobStdout},
		{method: http.MethodGet, match: jobSubpath("/stderr"), handler: (*Server).handleJobStderr},
		{method: http.MethodPost, match: jobSubpath("/cancel"), handler: (*Server).handleCancelJob},
		{method: http.MethodGet, match: pathPrefix("/v1/jobs/"), handler: (*Server).handleGetJob},
		{method: http.MethodPost, match: pathPrefix("/v1/tasks/"), handler: (*Server).handleTask},
		{method: "", match: pathPrefix("/v1/files/"), handler: (*Server).handleFiles},
	}
}

func pathIs(want string) func(*http.Request) bool {
	return func(r *http.Request) bool { return r.URL.Path == want }
}

func pathPrefix(prefix string) func(*http.Request) bool {
	return func(r *http.Request) bool { return hasPrefixPath(r.URL.Path, prefix) }
}

func jobSubpath(suffix string) func(*http.Request) bool {
	return func(r *http.Request) bool {
		path := r.URL.Path
		return hasPrefixPath(path, "/v1/jobs/") && hasSuffix(path, suffix)
	}
}
