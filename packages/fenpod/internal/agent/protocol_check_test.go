package agent

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod-core/protocol"
)

// infoServer answers /v1/info with version once answerFrom requests were seen;
// before that it answers 503, as a port forward does while the agent restarts.
func infoServer(t *testing.T, answerFrom int32, version string) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var hits atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/v1/info") {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if hits.Add(1) < answerFrom {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"version": version, "ready": true})
	}))
	t.Cleanup(ts.Close)
	return ts, &hits
}

func fastProtocolRetries(t *testing.T) {
	t.Helper()
	prev := protocolCheckPause
	protocolCheckPause = 5 * time.Millisecond
	t.Cleanup(func() { protocolCheckPause = prev })
}

func TestWaitGuestProtocolsWaitsThroughAnAgentRestart(t *testing.T) {
	fastProtocolRetries(t)
	// The first two requests fall into the restart; the third is answered.
	ts, hits := infoServer(t, 3, protocol.MinAgentVersion)
	c := Client{BaseURL: ts.URL, Token: "t"}
	if err := c.WaitGuestProtocols(time.Second, 5*time.Second); err != nil {
		t.Fatalf("an agent that comes back must pass: %v", err)
	}
	if got := hits.Load(); got != 3 {
		t.Fatalf("requests: %d, want 3", got)
	}
	// The single check, as before, fails on the same agent.
	ts2, _ := infoServer(t, 2, protocol.MinAgentVersion)
	if err := (Client{BaseURL: ts2.URL, Token: "t"}).CheckGuestProtocols(time.Second); err == nil {
		t.Fatal("CheckGuestProtocols asks once: an unanswered request is an error")
	}
}

func TestWaitGuestProtocolsGivesUpWhenTheAgentStaysAway(t *testing.T) {
	fastProtocolRetries(t)
	ts, hits := infoServer(t, 1<<30, protocol.MinAgentVersion)
	c := Client{BaseURL: ts.URL, Token: "t"}
	start := time.Now()
	err := c.WaitGuestProtocols(time.Second, 60*time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "did not answer") {
		t.Fatalf("err=%v", err)
	}
	if hits.Load() < 2 {
		t.Fatalf("asked %d time(s): want more than one", hits.Load())
	}
	if time.Since(start) > 3*time.Second {
		t.Fatalf("gave up after %s: the patience was 60ms", time.Since(start))
	}
}

func TestWaitGuestProtocolsFailsAtOnceOnAnAgentTooOld(t *testing.T) {
	fastProtocolRetries(t)
	ts, hits := infoServer(t, 1, "0.0.1")
	c := Client{BaseURL: ts.URL, Token: "t"}
	if err := c.WaitGuestProtocols(time.Second, 30*time.Second); err == nil {
		t.Fatal("an agent older than the minimum must be refused")
	}
	if got := hits.Load(); got != 1 {
		t.Fatalf("requests: %d: an answer the host cannot work with is final, not retried", got)
	}
}
