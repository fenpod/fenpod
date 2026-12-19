package agent

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// jobAgent is a guest agent whose one job never finishes until it is cancelled.
type jobAgent struct {
	mu        sync.Mutex
	cancelled []string
}

func (a *jobAgent) handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/v1/tasks/"):
			w.WriteHeader(http.StatusAccepted)
			_ = json.NewEncoder(w).Encode(map[string]any{"mode": "async", "ok": true, "jobId": "job-7"})
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/cancel"):
			a.mu.Lock()
			a.cancelled = append(a.cancelled, strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/v1/jobs/"), "/cancel"))
			a.mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "cancelled"})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/jobs/job-7":
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "running"})
		default:
			_ = json.NewEncoder(w).Encode(map[string]any{})
		}
	})
}

func (a *jobAgent) cancelledJobs() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]string(nil), a.cancelled...)
}

func TestRunTaskStopsTheGuestJobWhenTheHostGivesUp(t *testing.T) {
	guest := &jobAgent{}
	ts := httptest.NewServer(guest.handler())
	t.Cleanup(ts.Close)
	c := Client{BaseURL: ts.URL, Token: "tok"}

	res := c.RunTask("fenpod.catalog-plan", map[string]any{}, 1200*time.Millisecond)
	if res.OK || res.ExitCode != 124 {
		t.Fatalf("want a timeout (exit 124), got ok=%v exit=%d", res.OK, res.ExitCode)
	}
	if got := guest.cancelledJobs(); len(got) != 1 || got[0] != "job-7" {
		t.Fatalf("the guest job must be cancelled once on timeout, got %v", got)
	}
	if !strings.Contains(res.Error, "stopped") {
		t.Fatalf("the error should say the job was stopped: %q", res.Error)
	}
	if stopped, failed := CancelInFlightJobs(time.Second); stopped+failed != 0 {
		t.Fatalf("no job should be tracked after RunTask returned, got %d", stopped+failed)
	}
}

func TestCancelInFlightJobsStopsWhatIsBeingWaitedFor(t *testing.T) {
	guest := &jobAgent{}
	ts := httptest.NewServer(guest.handler())
	t.Cleanup(ts.Close)
	c := Client{BaseURL: ts.URL, Token: "tok"}

	finished := make(chan TaskRunResult, 1)
	go func() { finished <- c.RunTask("fenpod.catalog-plan", map[string]any{}, 4*time.Second) }()
	// Wait until the job is being polled, then interrupt as Ctrl-C does.
	deadline := time.Now().Add(3 * time.Second)
	for {
		inFlight.mu.Lock()
		n := len(inFlight.jobs)
		inFlight.mu.Unlock()
		if n == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the job was never tracked")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if stopped, failed := CancelInFlightJobs(time.Second); stopped != 1 || failed != 0 {
		t.Fatalf("want 1 job cancelled, got stopped=%d failed=%d", stopped, failed)
	}
	if got := guest.cancelledJobs(); len(got) == 0 || got[0] != "job-7" {
		t.Fatalf("cancel did not reach the guest: %v", got)
	}
	<-finished
}

func TestCancelJobToleratesFinishedAndMissingJobs(t *testing.T) {
	for _, code := range []int{http.StatusOK, http.StatusConflict, http.StatusNotFound} {
		code := code
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(code)
			_, _ = w.Write([]byte(`{}`))
		}))
		c := Client{BaseURL: ts.URL, Token: "tok"}
		if err := c.CancelJob("job-1", time.Second); err != nil {
			t.Fatalf("HTTP %d must not be an error: %v", code, err)
		}
		ts.Close()
	}
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{}`))
	}))
	t.Cleanup(ts.Close)
	c := Client{BaseURL: ts.URL, Token: "tok"}
	if err := c.CancelJob("job-1", time.Second); err == nil {
		t.Fatal("HTTP 500 must be an error")
	}
	if err := c.CancelJob("", time.Second); err != nil {
		t.Fatalf("an empty job id is a no-op: %v", err)
	}
}

func TestCancelInFlightJobsCountsFailures(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(ts.Close)
	done := trackJob(Client{BaseURL: ts.URL, Token: "tok"}, "job-x")
	t.Cleanup(done)
	if stopped, failed := CancelInFlightJobs(time.Second); stopped != 0 || failed != 1 {
		t.Fatalf("stopped=%d failed=%d", stopped, failed)
	}
}

func TestInterruptCancelMessage(t *testing.T) {
	cases := []struct {
		stopped, failed int
		want            string
	}{
		{0, 0, ""},
		{1, 0, "was stopped"},
		{0, 1, "could not be stopped"},
		{1, 1, "1 of 2 running installs"},
	}
	for _, tc := range cases {
		got := InterruptCancelMessage(tc.stopped, tc.failed)
		if (tc.want == "" && got != "") || !strings.Contains(got, tc.want) {
			t.Fatalf("%d/%d: %q", tc.stopped, tc.failed, got)
		}
		if tc.failed > 0 && strings.Contains(got, "was stopped") {
			t.Fatalf("%d/%d must not claim success: %q", tc.stopped, tc.failed, got)
		}
	}
}
