package ui

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/observability"
)

func TestActivityPageShowsInstallerLog(t *testing.T) {
	tr := observability.NewTracker(4)
	end := tr.Begin("task", "fenpod.toolchain-install visual-studio", "visual-studio")
	defer end()
	tr.SetWaitingOn("vs_setup.exe --passive --wait")
	tr.SetLogTail("Installing Microsoft.VisualStudio.Workload.ManagedDesktop")
	tr.SetTiming(90*time.Second, 10*time.Minute, 40*time.Minute, 10*time.Minute, true, true)

	h := Handler(Data{Obs: tr, StartedAt: time.Now(), Workdir: t.TempDir()})
	for _, path := range []string{"/ui/activity", "/ui/", "/ui/progress"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s status %d", path, rec.Code)
		}
		body := rec.Body.String()
		if !strings.Contains(body, "Installing Microsoft.VisualStudio.Workload.ManagedDesktop") {
			t.Fatalf("%s missing installer log:\n%s", path, body)
		}
		if !strings.Contains(body, "this step about 10m 00s left") {
			t.Fatalf("%s missing remaining time:\n%s", path, body)
		}
	}
}
