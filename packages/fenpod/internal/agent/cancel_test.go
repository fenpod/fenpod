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
	if n := CancelInFlightJobs(time.Second); n != 0 {
		t.Fatalf("no job should be tracked after RunTask returned, got %d", n)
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
	if n := CancelInFlightJobs(time.Second); n != 1 {
		t.Fatalf("want 1 job cancelled, got %d", n)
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
