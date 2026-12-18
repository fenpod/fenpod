package observability

import (
	"net/http"
	"strings"
	"time"
)

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func HTTPMiddleware(tracker *Tracker, next http.Handler) http.Handler {
	if tracker == nil {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		path := r.URL.Path
		if q := strings.TrimSpace(r.URL.RawQuery); q != "" {
			path = path + "?" + q
		}
		detail := ""
		if rec.status >= 400 {
			detail = http.StatusText(rec.status)
		}
		tracker.RecordHTTP(r.Method, path, rec.status, time.Since(start), detail)
	})
}
